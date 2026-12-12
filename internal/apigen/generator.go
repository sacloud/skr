// Copyright 2022-2026 The sacloud/skr Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package apigen

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

// Mode は生成器の種別を表します。生成型名の導出規則が IaaS と Ogen 系 API で異なります (ADR 0067)。
type Mode int

const (
	// ModeIaaS は IaaS API 生成器のモードです。固定名 Commands / API / APIFactory と、
	// 操作ごとの <操作名>Command を導出します。command_prefix は設定できません。
	ModeIaaS Mode = iota
	// ModeOgen は Ogen 系 API 生成器のモードです。設定の command_prefix から
	// <接頭辞>Commands などの型名と、操作ごとの <接頭辞><操作名>Command を導出します。
	ModeOgen
)

type Config struct {
	Package          string            `json:"package"`
	Resource         string            `json:"resource"`
	CommandPrefix    string            `json:"command_prefix,omitempty"`
	Imports          map[string]string `json:"imports"`
	FactoryArguments []Argument        `json:"factory_arguments,omitempty"`
	Operations       []Operation       `json:"operations"`

	// WiringTarget は internal/cli 配下の配線の代入先を表します (例: "IaaSAPI.Archive")。指定はドット区切りの
	// エクスポート済み識別子です。wiring に handwritten を指定した設定では使えません。
	WiringTarget string `json:"wiring_target,omitempty"`
	// SDKFactory は API クライアントを生成する式です (例: "archive.New")。限定子はコマンド package、
	// 設定の imports、mode 固有の共有 package の順に解決します。client_factory を指定した場合は client を、
	// 未指定の場合は c.Trace を引数に呼び出します。
	SDKFactory string `json:"sdk_factory,omitempty"`
	// ClientFactory は共有クライアントを生成する式です (IaaS: "iaasclient.New")。指定すると 2 段階の
	// factory クロージャを生成します。
	ClientFactory string `json:"client_factory,omitempty"`
	// Decoder は Runtime の DecodeRequest に接続する式です (例: "eventbusapi.DecodeRequest")。
	// 省略時は internal/cli の共有入力処理 (decodeRequest) を接続します。
	Decoder string `json:"decoder,omitempty"`
	// Wiring は配線対象から外す設定を明示します (例: "handwritten")。指定した設定は配線生成から除外され、
	// internal/cli の手書き init が接続を担当します。
	Wiring string `json:"wiring,omitempty"`
}

type Operation struct {
	Name        string `json:"name"`
	CommandName string `json:"command_name,omitempty"`
	Help        string `json:"help"`
	Method      string `json:"method"`
	RequestType string `json:"request_type,omitempty"`
	// NoRequestFlag は --request フラグの生成を抑制します。query params を受ける
	// list 操作など、API リクエスト JSON ではなく個別フラグのみで入力を受ける操作で
	// 使います。request_type は必須のまま (SDK 呼び出しの型として使う) で、
	// Request と個別フラグの併用チェック・JSON デコード経路を生成しません。
	NoRequestFlag   bool `json:"no_request_flag,omitempty"`
	RequestByValue  bool `json:"request_by_value,omitempty"`
	RequestOptional bool `json:"request_optional,omitempty"`
	// RequestInput は --request の扱いの宣言です。--request を生成する操作では必須です。
	// "plain" はリクエストが秘密情報を含まないことを宣言し、JSON の直接指定を受け付けます。
	// "protected" はリクエストが秘密情報を含められることを宣言し、@path と - だけを受け付けます。
	RequestInput     string `json:"request_input,omitempty"`
	ResponseType     string `json:"response_type,omitempty"`
	RequestHelp      string `json:"request_help,omitempty"`
	RequestValidator string `json:"request_validator,omitempty"`
	ValidateZone     bool   `json:"validate_zone,omitempty"`
	RequestTransform string `json:"request_transform,omitempty"`
	// RequestInputTransform は --request の入力をデコード前に調整する手書き関数です。
	// 入力は --request の値 (@path、-、インライン JSON) です。API のリクエスト型が
	// Provider のような必須項目をデコード時に要求し、フラグの値から生 JSON に設定する
	// 必要がある場合に使います。手書き操作でのみ指定できます。
	RequestInputTransform string `json:"request_input_transform,omitempty"`
	Handwritten           bool   `json:"handwritten,omitempty"`
	// HandwrittenInput は、入力の型 (<操作名>Input) を手書きにする指定です。生成器は入力の型を出力せず、
	// 親コマンドの core.Command のフィールド、API interface のメソッド、依存の注入だけを生成します。
	// 入力の型は、生成コードと同じ package に Request と Call を実装して置きます。
	// handwritten (コマンド構造体と Run を手書きにする従来の指定) とは併用できません。
	HandwrittenInput bool `json:"handwritten_input,omitempty"`
	// factory_arguments を持つ設定では、手書きの入力の型に FactoryArguments メソッドを実装します。
	// 戻り値は factory の引数と同じ型の並びで、生成コードが factory(in.FactoryArguments()) として呼び出します。
	// 種別を固定する操作は、フラグを持たずに固定の値を返します。
	// HandwrittenRequestType は、handwritten_input の操作で Request が返す型を Go の型の式で指定します
	// (例: "*kms.CreateParams"、"encryptRequest")。省略時は request_type へのポインター、
	// request_type もなければ core.NoRequest です。
	HandwrittenRequestType string `json:"handwritten_request_type,omitempty"`
	// InterfaceExclude は API interface からこの操作を除外します。手書き操作が
	// 種別ごとの SDK 操作に存在しないメソッド (eventbus の UpdateSecret など) で
	// 使います。手書き操作でのみ指定できます。
	InterfaceExclude bool           `json:"interface_exclude,omitempty"`
	Arguments        []Argument     `json:"arguments,omitempty"`
	Flags            []Flag         `json:"flags,omitempty"`
	RepeatedFlags    []RepeatedFlag `json:"repeated_flags,omitempty"`
}

type RepeatedFlag struct {
	Name  string `json:"name"`
	Field string `json:"field"`
	Help  string `json:"help"`
}

type Argument struct {
	Name     string `json:"name"`
	Field    string `json:"field"`
	Type     string `json:"type"`
	Help     string `json:"help"`
	Flag     bool   `json:"flag,omitempty"`
	Required bool   `json:"required,omitempty"`
}

type Flag struct {
	Name       string `json:"name"`
	Field      string `json:"field"`
	Type       string `json:"type"`
	Help       string `json:"help"`
	Required   bool   `json:"required,omitempty"`
	Pointer    bool   `json:"pointer,omitempty"`
	Conversion string `json:"conversion,omitempty"`
	Separator  string `json:"separator,omitempty"`
	Singleton  bool   `json:"singleton,omitempty"`
}

type importSpec struct {
	Alias string
	Path  string
}

// resolvedOperation は操作ごとのコマンド型名を導出した結果を表します。
type resolvedOperation struct {
	Operation
	// IsHandwritten は、入力の型を生成しない操作かどうかです。
	IsHandwritten bool
	CommandType   string
	// InputType は生成する入力の型の名前です (例: FindInput)。
	InputType string
	// RequestGoType は core.Operation の Req に渡す型です。リクエストを持たない操作は core.NoRequest です。
	RequestGoType string
	// RequestFlagType は埋め込む --request フラグの型です (core の PlainRequestFlag など)。
	RequestFlagType string
	// DecoderExpr は設定の decoder を、生成先 package から呼び出す式にしたものです。未指定は空です。
	DecoderExpr string
}

// resolvedConfig は生成型名を導出した設定を表します。テンプレートは導出後の型名を参照します。
type resolvedConfig struct {
	Config
	CommandsType string
	APIType      string
	FactoryType  string
	Operations   []resolvedOperation
}

// request_input に指定できる値です。
const (
	requestInputPlain     = "plain"
	requestInputProtected = "protected"
)

// isHandwritten は、操作の入力処理を手書きにするかを返します。
// コマンド構造体ごと手書きにする従来の指定と、入力の型だけを手書きにする指定の両方が該当します。
func (o Operation) isHandwritten() bool {
	return o.Handwritten || o.HandwrittenInput
}

// generatesRequestFlag は、操作に --request を生成するかを返します。
func (o Operation) generatesRequestFlag() bool {
	return !o.isHandwritten() && o.RequestType != "" && !o.NoRequestFlag
}

// typeNames は mode に応じてトップレベルの生成型名を導出します。
// IaaS は固定名、Ogen 系は設定の command_prefix から導出します。
func (c Config) typeNames(mode Mode) (commands, api, factory string) {
	if mode == ModeIaaS {
		return "Commands", "API", "APIFactory"
	}
	return c.CommandPrefix + "Commands", c.CommandPrefix + "API", c.CommandPrefix + "APIFactory"
}

// commandTypeName は mode に応じて操作ごとのコマンド型名を導出します。
// IaaS は <操作名>Command、Ogen 系は <接頭辞><操作名>Command です。
func (c Config) commandTypeName(mode Mode, operationName string) string {
	if mode == ModeIaaS {
		return operationName + "Command"
	}
	return c.CommandPrefix + operationName + "Command"
}

// resolve は mode に応じて生成型名を導出します。呼び出し前に Validate を行うこと。
func (c Config) resolve(mode Mode) resolvedConfig {
	commandsType, apiType, factoryType := c.typeNames(mode)
	operations := make([]resolvedOperation, 0, len(c.Operations))
	for _, operation := range c.Operations {
		commandType := c.commandTypeName(mode, operation.Name)
		resolved := resolvedOperation{
			Operation:       operation,
			IsHandwritten:   operation.isHandwritten(),
			CommandType:     commandType,
			InputType:       strings.TrimSuffix(commandType, "Command") + "Input",
			RequestGoType:   "core.NoRequest",
			RequestFlagType: "PlainRequestFlag",
		}
		if operation.RequestType != "" {
			resolved.RequestGoType = "*" + operation.RequestType
		}
		if operation.HandwrittenInput && operation.HandwrittenRequestType != "" {
			resolved.RequestGoType = operation.HandwrittenRequestType
		}
		if c.Decoder != "" {
			// 独自のデコード処理は生成先と同じ package に置くため、package の修飾を外して呼び出します
			resolved.DecoderExpr = strings.TrimPrefix(c.Decoder, c.Package+".")
			resolved.RequestFlagType = "PlainCustomRequestFlag"
			if operation.RequestInput == requestInputProtected {
				resolved.RequestFlagType = "ProtectedCustomRequestFlag"
			}
		} else if operation.RequestInput == requestInputProtected {
			resolved.RequestFlagType = "ProtectedRequestFlag"
		}
		operations = append(operations, resolved)
	}
	return resolvedConfig{
		Config:       c,
		CommandsType: commandsType,
		APIType:      apiType,
		FactoryType:  factoryType,
		Operations:   operations,
	}
}

type templateConfig struct {
	resolvedConfig
	Imports       []importSpec
	FactoryParams string
	UsesFmt       bool
	HasTimeFlag   bool
}

const sourceTemplate = `// Code generated by internal/apigen; DO NOT EDIT.
// API resource: {{.Resource}}.

package {{.Package}}

import (
	"context"
{{- if .UsesFmt }}
	"fmt"
{{- end }}
{{- if .HasTimeFlag }}
	"time"
{{- end }}

	"github.com/sacloud/skr/internal/core"
{{- range .Imports }}
	{{.Alias}} {{printf "%q" .Path}}
{{- end }}
)

type {{.CommandsType}} struct {
{{- range .Operations }}
{{- if .Handwritten }}
	{{.Name}} {{.CommandType}} {{commandTag .CommandName .Help}}
{{- else }}
	{{.Name}} core.Command[{{$.APIType}}, {{.RequestGoType}}, {{.InputType}}] {{commandTag .CommandName .Help}}
{{- end }}
{{- end }}
}

type {{.APIType}} interface {
{{- range .Operations }}
{{- if not .InterfaceExclude }}
	{{.Method}}(context.Context{{range .Arguments}}, {{.Type}}{{end}}{{if .RequestType}}, {{if not .RequestByValue}}*{{end}}{{.RequestType}}{{end}}) {{if .ResponseType}}({{.ResponseType}}, error){{else}}error{{end}}
{{- end }}
{{- end }}
}

type {{.FactoryType}} func({{.FactoryParams}}) ({{.APIType}}, error)

func New{{.CommandsType}}(runtime core.Runtime, factory {{.FactoryType}}) {{.CommandsType}} {
	var commands {{.CommandsType}}
{{- range .Operations }}
{{- if .Handwritten }}
	commands.{{.Name}}.runtime = runtime
	commands.{{.Name}}.factory = factory
{{- else if $.FactoryArguments }}
	core.BindWithInput(&commands.{{.Name}}, runtime, func(in {{.InputType}}) ({{$.APIType}}, error) {
		if factory == nil {
			return nil, core.ErrAPIFactoryNotSet
		}
{{- if .HandwrittenInput }}
		return factory(in.FactoryArguments())
{{- else }}
		return factory({{range $.FactoryArguments}}in.{{.Field}}, {{end}})
{{- end }}
	})
{{- else }}
	core.Bind(&commands.{{.Name}}, runtime, factory)
{{- end }}
{{- end }}
	return commands
}

{{range .Operations}}
{{- if not .IsHandwritten }}
// {{.InputType}} は {{.Name}} の入力です。
type {{.InputType}} struct {
{{- range $.FactoryArguments }}
	{{.Field}} {{.Type}} {{argumentFlagTag .Name .Help .Required}}
{{- end }}
{{- range .Arguments }}
{{- if .Flag }}
	{{.Field}} {{.Type}} {{argumentFlagTag .Name .Help .Required}}
{{- else }}
	{{.Field}} {{.Type}} {{argumentTag .Name .Help}}
{{- end }}
{{- end }}
{{- if .RequestType }}
{{- if not .NoRequestFlag }}
	core.{{.RequestFlagType}}{{if .RequestHelp}} {{requestHelpTag .RequestHelp}}{{end}}
{{- else }}
	core.NoRequestJSON
{{- end }}
{{- range .Flags }}
	{{.Field}} *{{.Type}} {{flagTag .Name .Help .Separator}}
{{- end }}
{{- range .RepeatedFlags }}
	{{.Field}} []string {{flagTag .Name .Help "none"}}
{{- end }}
{{- else }}
	core.NoRequestJSON
{{- end }}
}

// Request は入力を検証して API リクエストを組み立てます。
func (in {{.InputType}}) Request() ({{.RequestGoType}}, error) {
{{- if not .RequestType }}
	return core.NoRequest{}, nil
{{- else if .NoRequestFlag }}
	request := &{{.RequestType}}{}
{{- range .Flags }}
{{- if .Required }}
	if in.{{.Field}} == nil {
		return nil, fmt.Errorf("--{{.Name}} が必要です")
	}
{{- end }}
	if in.{{.Field}} != nil {
{{- if .Singleton }}
		request.{{.Field}} = []string{*in.{{.Field}}}
{{- else if .Conversion }}
		value := {{.Conversion}}(*in.{{.Field}})
{{- if .Pointer }}
		request.{{.Field}} = &value
{{- else }}
		request.{{.Field}} = value
{{- end }}
{{- else if .Pointer }}
		request.{{.Field}} = in.{{.Field}}
{{- else }}
		request.{{.Field}} = *in.{{.Field}}
{{- end }}
	}
{{- end }}
{{- if .RequestTransform }}
	if err := {{.RequestTransform}}(&in, request); err != nil {
		return nil, err
	}
{{- end }}
{{- if .ValidateZone }}
	if err := zones.ValidateSingleZone(request.Zone); err != nil {
		return nil, err
	}
{{- end }}
{{- if .RequestValidator }}
	if err := {{.RequestValidator}}(request); err != nil {
		return nil, err
	}
{{- end }}
	return request, nil
{{- else }}
	flagsSet := false
{{- range .Flags }}
	flagsSet = flagsSet || in.{{.Field}} != nil
{{- end }}
{{- range .RepeatedFlags }}
	flagsSet = flagsSet || len(in.{{.Field}}) != 0
{{- end }}
	request := &{{.RequestType}}{}
{{- if and .RequestOptional (not .Flags) (not .RepeatedFlags) (not .RequestTransform) (not .RequestInputTransform) }}
	if _, err := in.DecodeRequest({{if .DecoderExpr}}{{.DecoderExpr}}, {{end}}request, flagsSet); err != nil {
		return nil, err
	}
{{- else }}
{{- if .RequestInputTransform }}
	adjust := func(input string) (string, error) { return {{.RequestInputTransform}}(&in, input) }
	decoded, err := in.DecodeAdjustedRequest(adjust, {{if .DecoderExpr}}{{.DecoderExpr}}, {{end}}request, flagsSet)
{{- else }}
	decoded, err := in.DecodeRequest({{if .DecoderExpr}}{{.DecoderExpr}}, {{end}}request, flagsSet)
{{- end }}
	if err != nil {
		return nil, err
	}
	if !decoded {
{{- if or .Flags .RepeatedFlags }}
{{- if not .RequestOptional }}
		if !flagsSet {
{{- if .ValidateZone }}
			return nil, fmt.Errorf("--zone が必要です")
{{- else }}
			return nil, fmt.Errorf("--request または個別フラグが必要です")
{{- end }}
		}
{{- end }}
{{- else }}
{{- if not .RequestOptional }}
		return nil, fmt.Errorf("--request が必要です")
{{- end }}
{{- end }}
{{- range .Flags }}
{{- if .Required }}
		if in.{{.Field}} == nil {
			return nil, fmt.Errorf("--{{.Name}} が必要です")
		}
{{- end }}
		if in.{{.Field}} != nil {
{{- if .Singleton }}
			request.{{.Field}} = []string{*in.{{.Field}}}
{{- else if .Conversion }}
			value := {{.Conversion}}(*in.{{.Field}})
{{- if .Pointer }}
			request.{{.Field}} = &value
{{- else }}
			request.{{.Field}} = value
{{- end }}
{{- else if .Pointer }}
			request.{{.Field}} = in.{{.Field}}
{{- else }}
			request.{{.Field}} = *in.{{.Field}}
{{- end }}
		}
{{- end }}
{{- if .RequestTransform }}
		if err := {{.RequestTransform}}(&in, request); err != nil {
			return nil, err
		}
{{- end }}
	}
{{- end }}
{{- if .ValidateZone }}
	if err := zones.ValidateSingleZone(request.Zone); err != nil {
		return nil, err
	}
{{- end }}
{{- if .RequestValidator }}
	if err := {{.RequestValidator}}(request); err != nil {
		return nil, err
	}
{{- end }}
	return request, nil
{{- end }}
}

// Call は API を呼び出します。{{if not .ResponseType}}結果は出力しません。{{end}}
func (in {{.InputType}}) Call(ctx context.Context, api {{$.APIType}}, {{if .RequestType}}request{{else}}_{{end}} {{.RequestGoType}}) (any, error) {
{{- if .ResponseType }}
	return api.{{.Method}}(ctx{{range .Arguments}}, in.{{.Field}}{{end}}{{if .RequestType}}, {{if .RequestByValue}}*request{{else}}request{{end}}{{end}})
{{- else }}
	return nil, api.{{.Method}}(ctx{{range .Arguments}}, in.{{.Field}}{{end}}{{if .RequestType}}, {{if .RequestByValue}}*request{{else}}request{{end}}{{end}})
{{- end }}
}
{{- end }}
{{end}}`

func DecodeConfig(data []byte, mode Mode) (Config, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var config Config
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("decode generator config: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return Config{}, fmt.Errorf("decode generator config: multiple JSON values")
		}
		return Config{}, fmt.Errorf("decode generator config: trailing data: %w", err)
	}
	if err := config.Validate(mode); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (c Config) Validate(mode Mode) error {
	if !token.IsIdentifier(c.Package) || token.Lookup(c.Package).IsKeyword() {
		return fmt.Errorf("package must be a valid Go identifier")
	}
	// 接頭辞は mode に応じて扱いが変わります。IaaS は固定名のため設定できず、
	// Ogen 系はドメイン package 内の識別子として必須です。
	switch mode {
	case ModeIaaS:
		if c.CommandPrefix != "" {
			return fmt.Errorf("command_prefix is not supported for IaaS API generator configs")
		}
	case ModeOgen:
		if c.CommandPrefix == "" {
			return fmt.Errorf("command_prefix is required for Ogen API generator configs")
		}
		if !token.IsIdentifier(c.CommandPrefix) || !token.IsExported(c.CommandPrefix) {
			return fmt.Errorf("command_prefix must be an exported Go identifier")
		}
	default:
		return fmt.Errorf("unknown generator mode: %d", int(mode))
	}
	if err := c.validateWiring(mode); err != nil {
		return err
	}
	if strings.TrimSpace(c.Resource) == "" {
		return fmt.Errorf("resource must not be empty")
	}
	if len(c.Operations) == 0 {
		return fmt.Errorf("at least one operation is required")
	}

	aliases := map[string]bool{"context": true, "core": true, "fmt": true, "kong": true}
	for _, operation := range c.Operations {
		if operation.ValidateZone {
			aliases["zones"] = true
		}
	}
	for alias, path := range c.Imports {
		if !token.IsIdentifier(alias) || token.Lookup(alias).IsKeyword() || aliases[alias] {
			return fmt.Errorf("invalid or reserved import alias %q", alias)
		}
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("import path for alias %q must not be empty", alias)
		}
		aliases[alias] = true
	}

	factoryArgumentNames := make(map[string]bool, len(c.FactoryArguments))
	factoryArgumentFields := make(map[string]bool, len(c.FactoryArguments))
	for _, argument := range c.FactoryArguments {
		if !isKebabName(argument.Name) {
			return fmt.Errorf("factory argument name %q must be kebab-case", argument.Name)
		}
		if !token.IsIdentifier(argument.Field) || token.Lookup(argument.Field).IsKeyword() {
			return fmt.Errorf("factory argument field %q must be a valid Go identifier", argument.Field)
		}
		if factoryArgumentNames[argument.Name] || factoryArgumentFields[argument.Field] {
			return fmt.Errorf("duplicate factory argument name or field")
		}
		if argument.Type == "" {
			return fmt.Errorf("factory argument %q type must not be empty", argument.Name)
		}
		if err := validateType(argument.Type); err != nil {
			return fmt.Errorf("factory argument %q type: %w", argument.Name, err)
		}
		if strings.TrimSpace(argument.Help) == "" {
			return fmt.Errorf("factory argument %q help must not be empty", argument.Name)
		}
		factoryArgumentNames[argument.Name] = true
		factoryArgumentFields[argument.Field] = true
	}

	operations := make(map[string]bool, len(c.Operations))
	methods := make(map[string]bool, len(c.Operations))
	commandNames := make(map[string]bool, len(c.Operations))
	commandNamesSet := 0
	commandsType, apiType, factoryType := c.typeNames(mode)
	commandTypes := make(map[string]bool)
	for _, name := range []string{commandsType, apiType, factoryType} {
		if err := registerGeneratedTypeName(commandTypes, name); err != nil {
			return err
		}
	}
	// request_transform と request_input_transform は、生成コードが直接呼び出す package 内の関数名です
	transforms := make(map[string]bool)
	requestValidatorReservedNames := map[string]bool{
		"in": true, "ctx": true, "api": true, "flagsSet": true, "request": true, "decoded": true, "adjust": true, "err": true,
	}
	requestValidators := make(map[string]string)
	for i, operation := range c.Operations {
		if !token.IsIdentifier(operation.Name) || token.Lookup(operation.Name).IsKeyword() {
			return fmt.Errorf("operation %d name must be a valid Go identifier", i)
		}
		if operation.CommandName != "" {
			if !isKebabName(operation.CommandName) {
				return fmt.Errorf("operation %q command_name must be kebab-case", operation.Name)
			}
			if commandNames[operation.CommandName] {
				return fmt.Errorf("duplicate command name %q", operation.CommandName)
			}
			commandNames[operation.CommandName] = true
			commandNamesSet++
		}
		operationType := c.commandTypeName(mode, operation.Name)
		if operations[operation.Name] {
			return fmt.Errorf("duplicate operation name %q", operation.Name)
		}
		// 手書き操作は <操作名>Command を package に置き、生成する操作は入力の型 <操作名>Input を出力します
		if !operation.Handwritten {
			operationType = strings.TrimSuffix(operationType, "Command") + "Input"
		}
		if operation.Handwritten && operation.HandwrittenInput {
			return fmt.Errorf("operation %q handwritten cannot be combined with handwritten_input", operation.Name)
		}
		if err := validateType(operation.HandwrittenRequestType); err != nil {
			return fmt.Errorf("operation %q handwritten_request_type: %w", operation.Name, err)
		}
		if operation.HandwrittenRequestType != "" && !operation.HandwrittenInput {
			return fmt.Errorf("operation %q handwritten_request_type requires handwritten_input", operation.Name)
		}
		if err := registerGeneratedTypeName(commandTypes, operationType); err != nil {
			return err
		}
		if !token.IsIdentifier(operation.Method) || token.Lookup(operation.Method).IsKeyword() {
			return fmt.Errorf("operation %q method must be a valid Go identifier", operation.Name)
		}
		if methods[operation.Method] {
			return fmt.Errorf("duplicate SDK method %q", operation.Method)
		}
		if strings.TrimSpace(operation.Help) == "" {
			return fmt.Errorf("operation %q help must not be empty", operation.Name)
		}
		if err := validateType(operation.RequestType); err != nil {
			return fmt.Errorf("operation %q request_type: %w", operation.Name, err)
		}
		if operation.RequestByValue && operation.RequestType == "" {
			return fmt.Errorf("operation %q request_by_value requires request_type", operation.Name)
		}
		if operation.RequestOptional && operation.RequestType == "" {
			return fmt.Errorf("operation %q request_optional requires request_type", operation.Name)
		}
		// no_request_flag は個別フラグ経路だけで構築できる操作 (query params を受ける list など) のための設定。
		// 手書き操作や request_type がない操作、フラグがない操作と組み合わせても意味がないため拒否します。
		if operation.NoRequestFlag {
			if operation.RequestType == "" {
				return fmt.Errorf("operation %q no_request_flag requires request_type", operation.Name)
			}
			if operation.RequestInputTransform != "" {
				return fmt.Errorf("operation %q no_request_flag cannot be combined with request_input_transform", operation.Name)
			}
			if operation.isHandwritten() {
				return fmt.Errorf("operation %q no_request_flag cannot be combined with handwritten", operation.Name)
			}
			if len(operation.Flags) == 0 && len(operation.RepeatedFlags) == 0 {
				return fmt.Errorf("operation %q no_request_flag requires flags or repeated_flags", operation.Name)
			}
		}
		if operation.RequestInput == requestInputProtected && (operation.RequestOptional ||
			len(operation.Flags) > 0 || len(operation.RepeatedFlags) > 0) {
			return fmt.Errorf("operation %q request_input protected cannot be combined with request_optional, flags, or repeated_flags", operation.Name)
		}
		if operation.ValidateZone && (operation.RequestType == "" || operation.isHandwritten()) {
			return fmt.Errorf("operation %q validate_zone requires a generated request operation", operation.Name)
		}
		// interface_exclude は、手書き操作が SDK 操作ごとに存在しない場合 (eventbus の
		// UpdateSecret など) に API interface への組み込みを避けるために使います。
		if operation.InterfaceExclude && !operation.isHandwritten() {
			return fmt.Errorf("operation %q interface_exclude requires handwritten", operation.Name)
		}
		if err := validateType(operation.ResponseType); err != nil {
			return fmt.Errorf("operation %q response_type: %w", operation.Name, err)
		}
		if operation.RequestValidator != "" &&
			(!token.IsIdentifier(operation.RequestValidator) || token.Lookup(operation.RequestValidator).IsKeyword()) {
			return fmt.Errorf("operation %q request_validator must be a valid Go identifier", operation.Name)
		}
		if operation.RequestValidator != "" && operation.RequestType == "" {
			return fmt.Errorf("operation %q request_validator requires a request_type", operation.Name)
		}
		if operation.RequestValidator != "" {
			if requestValidatorReservedNames[operation.RequestValidator] {
				return fmt.Errorf("request_validator %q conflicts with a generated local name", operation.RequestValidator)
			}
			if aliases[operation.RequestValidator] {
				return fmt.Errorf("request_validator %q conflicts with an import alias", operation.RequestValidator)
			}
			if requestType, exists := requestValidators[operation.RequestValidator]; exists && requestType != operation.RequestType {
				return fmt.Errorf("request_validator %q is used with multiple request types", operation.RequestValidator)
			}
			requestValidators[operation.RequestValidator] = operation.RequestType
		}
		if operation.RequestTransform != "" {
			if !token.IsIdentifier(operation.RequestTransform) || !token.IsExported(operation.RequestTransform) {
				return fmt.Errorf("operation %q request_transform must be an exported Go identifier", operation.Name)
			}
			if operation.RequestType == "" || operation.isHandwritten() {
				return fmt.Errorf("operation %q request_transform requires a generated request operation", operation.Name)
			}
			if transforms[operation.RequestTransform] {
				return fmt.Errorf("duplicate request transform name %q", operation.RequestTransform)
			}
			transforms[operation.RequestTransform] = true
		}
		// request_input_transform はデコード前に --request の生 JSON を調整する手書き関数です。
		// 手書き操作はリクエスト処理を自身で実装するため対象外です。
		if operation.RequestInputTransform != "" {
			if !token.IsIdentifier(operation.RequestInputTransform) || !token.IsExported(operation.RequestInputTransform) {
				return fmt.Errorf("operation %q request_input_transform must be an exported Go identifier", operation.Name)
			}
			if operation.RequestType == "" || operation.isHandwritten() {
				return fmt.Errorf("operation %q request_input_transform requires a generated request operation", operation.Name)
			}
			if transforms[operation.RequestInputTransform] {
				return fmt.Errorf("duplicate request transform name %q", operation.RequestInputTransform)
			}
			transforms[operation.RequestInputTransform] = true
		}
		if len(operation.RepeatedFlags) > 0 && operation.RequestTransform == "" {
			return fmt.Errorf("operation %q repeated_flags requires request_transform", operation.Name)
		}
		if operation.RequestType == "" && len(operation.Flags) > 0 {
			return fmt.Errorf("operation %q cannot define flags without request_type", operation.Name)
		}
		if operation.isHandwritten() && len(operation.Flags) > 0 {
			return fmt.Errorf("handwritten operation %q cannot define generated flags", operation.Name)
		}
		argumentNames := make(map[string]bool, len(operation.Arguments))
		cliNames := make(map[string]bool, len(operation.Arguments)+len(operation.Flags))
		// 入力の型のメソッドと、埋め込む --request フラグが持つ名前は、フィールド名に使えません
		fields := map[string]bool{
			"Request": true, "Call": true,
			"PlainRequestFlag": true, "ProtectedRequestFlag": true, "PlainCustomRequestFlag": true, "ProtectedCustomRequestFlag": true, "NoRequestJSON": true,
			"AllowUnknownFields": true, "DecodeRequest": true, "DecodeAdjustedRequest": true,
		}
		for _, argument := range c.FactoryArguments {
			cliNames[argument.Name] = true
			fields[argument.Field] = true
		}
		if operation.RequestType != "" {
			cliNames["request"] = true
			cliNames["allow-unknown-fields"] = true
		}
		for _, argument := range operation.Arguments {
			if !isKebabName(argument.Name) {
				return fmt.Errorf("operation %q argument name %q must be kebab-case", operation.Name, argument.Name)
			}
			if !token.IsIdentifier(argument.Field) || token.Lookup(argument.Field).IsKeyword() {
				return fmt.Errorf("operation %q argument field %q must be a valid Go identifier", operation.Name, argument.Field)
			}
			if argumentNames[argument.Name] || fields[argument.Field] || cliNames[argument.Name] {
				return fmt.Errorf("operation %q has duplicate argument name or field", operation.Name)
			}
			if argument.Type == "" {
				return fmt.Errorf("operation %q argument %q type must not be empty", operation.Name, argument.Name)
			}
			if err := validateType(argument.Type); err != nil {
				return fmt.Errorf("operation %q argument %q type: %w", operation.Name, argument.Name, err)
			}
			if strings.TrimSpace(argument.Help) == "" {
				return fmt.Errorf("operation %q argument %q help must not be empty", operation.Name, argument.Name)
			}
			argumentNames[argument.Name] = true
			cliNames[argument.Name] = true
			fields[argument.Field] = true
		}
		flagNames := make(map[string]bool, len(operation.Flags))
		for _, flag := range operation.Flags {
			if !isKebabName(flag.Name) {
				return fmt.Errorf("operation %q flag name %q must be kebab-case", operation.Name, flag.Name)
			}
			if !token.IsIdentifier(flag.Field) || token.Lookup(flag.Field).IsKeyword() {
				return fmt.Errorf("operation %q flag field %q must be a valid Go identifier", operation.Name, flag.Field)
			}
			if flagNames[flag.Name] || fields[flag.Field] || cliNames[flag.Name] {
				return fmt.Errorf("operation %q has duplicate flag name or field", operation.Name)
			}
			flagNames[flag.Name] = true
			cliNames[flag.Name] = true
			fields[flag.Field] = true
			switch flag.Type {
			case "string", "bool", "int", "int64", "time.Time", "[]string":
			default:
				return fmt.Errorf("operation %q flag %q has unsupported type %q", operation.Name, flag.Name, flag.Type)
			}
			if flag.Type == "[]string" && (flag.Name != "tags" || flag.Field != "Tags" || flag.Separator != ",") {
				return fmt.Errorf("operation %q flag %q: []string is supported only for the tags flag mapped to Tags with separator %q", operation.Name, flag.Name, ",")
			}
			if flag.Separator != "" && flag.Type != "[]string" {
				return fmt.Errorf("operation %q flag %q separator requires []string type", operation.Name, flag.Name)
			}
			if flag.Singleton && (operation.Name != "Find" || flag.Name != "name" || flag.Field != "Names" ||
				flag.Type != "string" || flag.Pointer || flag.Conversion != "" || flag.Separator != "") {
				return fmt.Errorf("operation %q flag %q: singleton supports only a string name flag mapped to Find Names without pointer, conversion, or separator", operation.Name, flag.Name)
			}
			if strings.TrimSpace(flag.Help) == "" {
				return fmt.Errorf("operation %q flag %q help must not be empty", operation.Name, flag.Name)
			}
			if err := validateType(flag.Conversion); err != nil {
				return fmt.Errorf("operation %q flag %q conversion: %w", operation.Name, flag.Name, err)
			}
			if flag.Conversion != "" && flag.Pointer && strings.HasPrefix(flag.Conversion, "*") {
				return fmt.Errorf("operation %q flag %q pointer conversion must name a value type", operation.Name, flag.Name)
			}
		}
		for _, flag := range operation.RepeatedFlags {
			if !isKebabName(flag.Name) {
				return fmt.Errorf("operation %q repeated flag name %q must be kebab-case", operation.Name, flag.Name)
			}
			if !token.IsIdentifier(flag.Field) || token.Lookup(flag.Field).IsKeyword() {
				return fmt.Errorf("operation %q repeated flag field %q must be a valid Go field identifier", operation.Name, flag.Field)
			}
			if fields[flag.Field] || cliNames[flag.Name] {
				return fmt.Errorf("operation %q has duplicate repeated flag name or field", operation.Name)
			}
			if strings.TrimSpace(flag.Help) == "" {
				return fmt.Errorf("operation %q repeated flag %q help must not be empty", operation.Name, flag.Name)
			}
			fields[flag.Field] = true
			cliNames[flag.Name] = true
		}
		operations[operation.Name] = true
		methods[operation.Method] = true
	}
	if commandNamesSet != 0 && commandNamesSet != len(c.Operations) {
		return fmt.Errorf("command_name must be specified for every operation or none")
	}
	// 導出された生成型名全体がインポートエイリアスと衝突しないことを検証します
	for name := range commandTypes {
		if aliases[name] {
			return fmt.Errorf("generated type %q conflicts with an import alias", name)
		}
	}
	for name := range requestValidators {
		if commandTypes[name] {
			return fmt.Errorf("request_validator %q conflicts with a generated type name", name)
		}
		if transforms[name] {
			return fmt.Errorf("request_validator %q conflicts with a request transform", name)
		}
	}
	for name := range transforms {
		if commandTypes[name] {
			return fmt.Errorf("request transform %q conflicts with a generated type name", name)
		}
	}
	constructorName := "New" + commandsType
	if commandTypes[constructorName] {
		return fmt.Errorf("generated constructor %q conflicts with a generated type name", constructorName)
	}
	if requestValidators[constructorName] != "" {
		return fmt.Errorf("generated constructor %q conflicts with a request_validator", constructorName)
	}
	if transforms[constructorName] {
		return fmt.Errorf("generated constructor %q conflicts with a request transform", constructorName)
	}
	if aliases[constructorName] {
		return fmt.Errorf("generated constructor %q conflicts with an import alias", constructorName)
	}
	// --request を生成する操作では、リクエストが秘密情報を含められるかの宣言を必須にします。
	// 省略時の既定値を設けないため、書き忘れは生成前にエラーになります。
	// 他の設定の誤りを先に報告するため、最後に検査します
	for _, operation := range c.Operations {
		if operation.generatesRequestFlag() {
			if operation.RequestInput != requestInputPlain && operation.RequestInput != requestInputProtected {
				return fmt.Errorf("operation %q request_input must be %q or %q", operation.Name, requestInputPlain, requestInputProtected)
			}
		} else if operation.RequestInput != "" {
			return fmt.Errorf("operation %q request_input requires a generated --request flag", operation.Name)
		}
	}
	return nil
}

// registerGeneratedTypeName は生成型名を一つの名前集合へ順に登録し、重複を拒否します。
// Commands / API / Factory のトップレベル型と操作ごとの型を同じ集合で検査して、
// 型の重複宣言でコンパイルできない生成コードを出力する前にエラーにします。
func registerGeneratedTypeName(names map[string]bool, name string) error {
	if names[name] {
		return fmt.Errorf("duplicate generated type name %q", name)
	}
	names[name] = true
	return nil
}

func validateType(value string) error {
	if value == "" {
		return nil
	}
	if _, err := parser.ParseExpr(value); err != nil {
		return fmt.Errorf("invalid Go type %q: %w", value, err)
	}
	return nil
}

func isKebabName(value string) bool {
	if value == "" || strings.HasPrefix(value, "-") || strings.HasSuffix(value, "-") || strings.Contains(value, "--") {
		return false
	}
	for _, r := range value {
		if r != '-' && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func Generate(config Config, mode Mode) ([]byte, error) {
	if err := config.Validate(mode); err != nil {
		return nil, err
	}
	resolved := config.resolve(mode)
	imports := make([]importSpec, 0, len(config.Imports))
	for alias, path := range config.Imports {
		imports = append(imports, importSpec{Alias: alias, Path: path})
	}
	for _, operation := range config.Operations {
		if operation.ValidateZone {
			imports = append(imports, importSpec{Alias: "zones", Path: "github.com/sacloud/skr/internal/iaas/zones"})
			break
		}
	}
	sort.Slice(imports, func(i, j int) bool { return imports[i].Alias < imports[j].Alias })
	// 生成コードが fmt を使うのは、必須の入力がない場合のエラーを返す操作があるときだけです
	usesFmt := false
	for _, operation := range config.Operations {
		if operation.isHandwritten() || operation.RequestType == "" {
			continue
		}
		if !operation.NoRequestFlag && !operation.RequestOptional {
			usesFmt = true
		}
		for _, flag := range operation.Flags {
			if flag.Required {
				usesFmt = true
			}
		}
	}
	// time.Time フラグ・引数は Kong が RFC3339 でデコードするため、生成コードに標準ライブラリの time を含める
	hasTimeFlag := false
	for _, operation := range config.Operations {
		for _, flag := range operation.Flags {
			if flag.Type == "time.Time" {
				hasTimeFlag = true
				break
			}
		}
		for _, argument := range operation.Arguments {
			if argument.Type == "time.Time" || argument.Type == "*time.Time" {
				hasTimeFlag = true
				break
			}
		}
	}
	factoryParams := make([]string, 0, len(config.FactoryArguments))
	for _, argument := range config.FactoryArguments {
		factoryParams = append(factoryParams, argument.Field+" "+argument.Type)
	}

	tmpl, err := template.New("api").Funcs(template.FuncMap{
		"commandTag": func(name, help string) string {
			tag := "cmd:\"\""
			if name != "" {
				tag += " name:" + strconv.Quote(name)
			}
			tag += " help:" + strconv.Quote(help)
			return strconv.Quote(tag)
		},
		"flagTag": func(name, help, separator string) string {
			tag := "name:" + strconv.Quote(name) + " help:" + strconv.Quote(help)
			if separator != "" {
				tag += " sep:" + strconv.Quote(separator)
			}
			return strconv.Quote(tag)
		},
		"argumentTag": func(name, help string) string {
			return strconv.Quote("arg:\"\" name:" + strconv.Quote(name) + " help:" + strconv.Quote(help))
		},
		"argumentFlagTag": func(name, help string, required bool) string {
			tag := "name:" + strconv.Quote(name) + " help:" + strconv.Quote(help)
			if required {
				tag += " required:\"\""
			}
			return strconv.Quote(tag)
		},
		// requestHelpTag は、--request のヘルプの末尾に足すコマンドごとの補足を kong の変数として渡します
		"requestHelpTag": func(help string) string {
			return strconv.Quote("set:" + strconv.Quote("request_help="+help))
		},
	}).Parse(sourceTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse source template: %w", err)
	}
	var source bytes.Buffer
	if err := tmpl.Execute(&source, templateConfig{
		resolvedConfig: resolved,
		Imports:        imports,
		FactoryParams:  strings.Join(factoryParams, ", "),
		UsesFmt:        usesFmt,
		HasTimeFlag:    hasTimeFlag,
	}); err != nil {
		return nil, fmt.Errorf("render source: %w", err)
	}
	formatted, err := format.Source(source.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated source: %w", err)
	}
	return formatted, nil
}
