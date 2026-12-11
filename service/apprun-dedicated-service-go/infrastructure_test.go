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

package apprundedicated

import (
	"context"
	"errors"
	"testing"
	"time"

	cluster "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/cluster"
	v1 "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/v1"
	"github.com/stretchr/testify/require"
)

// readMutatingClusterAPI は Read の応答を加工する cluster.ClusterAPI です。
// 応答の不整合を再現するために使います。
type readMutatingClusterAPI struct {
	cluster.ClusterAPI
	mutate func(*cluster.ClusterDetail)
}

func (m *readMutatingClusterAPI) Read(ctx context.Context, id v1.ClusterID) (*cluster.ClusterDetail, error) {
	detail, err := m.ClusterAPI.Read(ctx, id)
	if err != nil {
		return nil, err
	}
	m.mutate(detail)
	return detail, nil
}

func TestCreateAutoScalingGroup(t *testing.T) {
	t.Run("作成後にワーカノードが healthy になるまで待つ", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		s := newTestService(t, f)

		var result *CreateAutoScalingGroupResult
		var node *fakeWorkerNode
		err := runWithTicksAndHook(t, s, func() error {
			var err error
			result, err = s.CreateAutoScalingGroup(t.Context(), "c1", "asg1", "is1a", "@cloudservice/worker/001", []v1.Ipv4{"210.188.224.10"}, 1, 3, nil)
			return err
		}, func() {
			if node == nil {
				// 最初の tick で creating 状態のノードが現れる。
				node = f.addWorkerNode(t, "c1", "asg1", v1.WorkerNodeStatusCreating)
				return
			}
			// 2 回目以降の tick で healthy に遷移する。
			f.setWorkerNodeStatus(t, node, v1.WorkerNodeStatusHealthy)
		})
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, "c1", result.Cluster)
		require.Equal(t, "asg1", result.Name)
		require.NotEmpty(t, result.AutoScalingGroupID)
		require.Equal(t, "is1a", result.Zone)
		require.Equal(t, "@cloudservice/worker/001", result.WorkerServiceClassPath)
		require.Equal(t, int32(1), result.MinNodes)
		require.Equal(t, int32(3), result.MaxNodes)
	})

	t.Run("NoWait では healthy 待ちを省略", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		s := newTestService(t, f)

		result, err := s.CreateAutoScalingGroup(t.Context(), "c1", "asg1", "is1a", "@cloudservice/worker/001", []v1.Ipv4{"210.188.224.10"}, 1, 3, &CreateAutoScalingGroupOptions{NoWait: true})
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, "asg1", result.Name)
	})

	t.Run("ノードが unhealthy のままではタイムアウトする", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		s := newTestService(t, f)

		var node *fakeWorkerNode
		err := runWithTicksAndHook(t, s, func() error {
			_, err := s.CreateAutoScalingGroup(t.Context(), "c1", "asg1", "is1a", "@cloudservice/worker/001", []v1.Ipv4{"210.188.224.10"}, 1, 3, nil)
			return err
		}, func() {
			if node == nil {
				node = f.addWorkerNode(t, "c1", "asg1", v1.WorkerNodeStatusUnhealthy)
			}
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "待機がタイムアウトしました")
	})

	t.Run("クラスタが存在しない", func(t *testing.T) {
		f := newFakeSDK(t)
		s := newTestService(t, f)

		_, err := s.CreateAutoScalingGroup(t.Context(), "c1", "asg1", "is1a", "@cloudservice/worker/001", []v1.Ipv4{"210.188.224.10"}, 1, 3, nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "クラスタ \"c1\" が見つかりません")
	})

	t.Run("同名のグループが既に存在", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		f.addAutoScalingGroup(t, "c1", "asg1", "is1a", "@cloudservice/worker/001", 1, 3)
		s := newTestService(t, f)

		_, err := s.CreateAutoScalingGroup(t.Context(), "c1", "asg1", "is1a", "@cloudservice/worker/001", []v1.Ipv4{"210.188.224.10"}, 1, 3, nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "オートスケーリンググループ \"asg1\" は既に存在します")
	})
}

func TestDeleteAutoScalingGroup(t *testing.T) {
	t.Run("削除して不在確認まで行う", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		f.addAutoScalingGroup(t, "c1", "asg1", "is1a", "@cloudservice/worker/001", 1, 3)
		s := newTestService(t, f)

		result, err := s.DeleteAutoScalingGroup(t.Context(), "c1", "asg1", nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, "c1", result.Cluster)
		require.Equal(t, "asg1", result.Name)
		require.NotEmpty(t, result.AutoScalingGroupID)

		_, err = s.DeleteAutoScalingGroup(t.Context(), "c1", "asg1", nil)
		require.Error(t, err)
		var notFound *AutoScalingGroupNotFoundError
		require.ErrorAs(t, err, &notFound)
	})

	t.Run("NoWait では削除完了待ちを省略", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		f.addAutoScalingGroup(t, "c1", "asg1", "is1a", "@cloudservice/worker/001", 1, 3)
		s := newTestService(t, f)

		result, err := s.DeleteAutoScalingGroup(t.Context(), "c1", "asg1", &DeleteAutoScalingGroupOptions{NoWait: true})
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, "asg1", result.Name)
		require.Len(t, f.asgs, 1)
		require.True(t, f.asgs[0].deleted)
	})

	t.Run("既に削除済み", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		asg := f.addAutoScalingGroup(t, "c1", "asg1", "is1a", "@cloudservice/worker/001", 1, 3)
		asg.deleted = true
		s := newTestService(t, f)

		_, err := s.DeleteAutoScalingGroup(t.Context(), "c1", "asg1", nil)
		require.Error(t, err)
		var notFound *AutoScalingGroupNotFoundError
		require.ErrorAs(t, err, &notFound)
	})

	t.Run("グループが存在しない", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		s := newTestService(t, f)

		_, err := s.DeleteAutoScalingGroup(t.Context(), "c1", "asg1", nil)
		require.Error(t, err)
		var notFound *AutoScalingGroupNotFoundError
		require.ErrorAs(t, err, &notFound)
	})
}

func TestDeleteCluster(t *testing.T) {
	t.Run("関連リソースがなければ削除", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		s := newTestService(t, f)

		result, err := s.DeleteCluster(t.Context(), "c1", nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, "c1", result.Name)
		require.NotEmpty(t, result.ClusterID)
		require.True(t, f.clusters[0].deleted)

		_, err = s.DeleteCluster(t.Context(), "c1", nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "クラスタ \"c1\" が見つかりません")
	})

	t.Run("アプリケーションが残っていると中断", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		f.addApp(t, "c1", "app1")
		s := newTestService(t, f)

		_, err := s.DeleteCluster(t.Context(), "c1", nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "削除対象外のリソースが残っています")
		require.Contains(t, err.Error(), "application \"app1\"")
		require.False(t, f.clusters[0].deleted)
	})

	t.Run("オートスケーリンググループが残っていると中断", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		f.addAutoScalingGroup(t, "c1", "asg1", "is1a", "@cloudservice/worker/001", 1, 3)
		s := newTestService(t, f)

		_, err := s.DeleteCluster(t.Context(), "c1", nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "削除対象外のリソースが残っています")
		require.Contains(t, err.Error(), "auto-scaling-group \"asg1\"")
		require.False(t, f.clusters[0].deleted)
	})

	t.Run("クラスタが存在しない", func(t *testing.T) {
		f := newFakeSDK(t)
		s := newTestService(t, f)

		_, err := s.DeleteCluster(t.Context(), "c1", nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "クラスタ \"c1\" が見つかりません")
	})
}

func TestCreateCluster(t *testing.T) {
	t.Run("待受ポートと Let's Encrypt なしで作成", func(t *testing.T) {
		f := newFakeSDK(t)
		s := newTestService(t, f)

		result, err := s.CreateCluster(t.Context(), "c1", "sp-000000000", nil, nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, "c1", result.Name)
		require.NotEmpty(t, result.ClusterID)
		require.Equal(t, int64(fakeClusterCreatedAt), result.Created)
		require.False(t, result.HasLetsEncryptEmail)
		require.Empty(t, result.Ports)
		require.Equal(t, "sp-000000000", result.ServicePrincipalID)
		// 待受ポートを指定しない場合も、リクエストには空配列の ports を送ります。
		require.Len(t, f.createClusterCalls, 1)
		require.NotNil(t, f.createClusterCalls[0].Ports)
		require.Empty(t, f.createClusterCalls[0].Ports)
		require.Nil(t, f.createClusterCalls[0].LetsEncryptEmail)
	})

	t.Run("待受ポートと Let's Encrypt のメールアドレスを指定", func(t *testing.T) {
		f := newFakeSDK(t)
		s := newTestService(t, f)

		email := "ops@example.com"
		ports := []v1.ClusterLoadBalancerPort{
			{Port: 80, Protocol: v1.ClusterLoadBalancerPortProtocolHTTP},
			{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS},
		}
		result, err := s.CreateCluster(t.Context(), "c1", "sp-000000000", ports, &email)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.True(t, result.HasLetsEncryptEmail)
		require.Equal(t, ports, result.Ports)
		require.Equal(t, ports, f.createClusterCalls[0].Ports)
		require.Equal(t, &email, f.createClusterCalls[0].LetsEncryptEmail)
	})

	t.Run("同名のクラスタが既に存在", func(t *testing.T) {
		f := newFakeSDK(t)
		f.addCluster(t, "c1")
		s := newTestService(t, f)

		_, err := s.CreateCluster(t.Context(), "c1", "sp-000000000", nil, nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "クラスタ \"c1\" は既に存在します")
		require.Empty(t, f.createClusterCalls)
	})

	t.Run("同名のクラスタが後続ページに存在", func(t *testing.T) {
		f := newFakeSDK(t)
		for i := 0; i < 3; i++ {
			f.addCluster(t, "c0")
		}
		f.addCluster(t, "c1")
		s := pagingService(t, f, 1)

		// ページサイズ 1 で同名が 4 ページ目にあっても、作成前に検出して中断します。
		_, err := s.CreateCluster(t.Context(), "c1", "sp-000000000", nil, nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "クラスタ \"c1\" は既に存在します")
		require.Empty(t, f.createClusterCalls)
	})

	t.Run("読み戻しが指定内容と不一致", func(t *testing.T) {
		f := newFakeSDK(t)
		s := newTestService(t, f)
		s.clusterAPI = &readMutatingClusterAPI{
			ClusterAPI: f.cluster,
			mutate: func(d *cluster.ClusterDetail) {
				d.Ports = []v1.ClusterLoadBalancerPort{
					{Port: 8080, Protocol: v1.ClusterLoadBalancerPortProtocolTCP},
				}
			},
		}
		email := "ops@example.com"
		_, err := s.CreateCluster(t.Context(), "c1", "sp-000000000",
			[]v1.ClusterLoadBalancerPort{{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS}}, &email)
		require.Error(t, err)
		require.Contains(t, err.Error(), "作成したクラスタ \"c1\" の応答が指定内容と一致しません")
		require.Contains(t, err.Error(), "待受ポート")
	})

	t.Run("読み戻しの待受ポートが指定と順序違いでも一致として扱う", func(t *testing.T) {
		f := newFakeSDK(t)
		s := newTestService(t, f)
		s.clusterAPI = &readMutatingClusterAPI{
			ClusterAPI: f.cluster,
			mutate: func(d *cluster.ClusterDetail) {
				// API 応答の待受ポートの順序は指定順になるとは限らないため、
				// 指定と順序違いの応答を返します。
				d.Ports = []v1.ClusterLoadBalancerPort{
					{Port: 80, Protocol: v1.ClusterLoadBalancerPortProtocolHTTP},
					{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS},
					{Port: 55, Protocol: v1.ClusterLoadBalancerPortProtocolTCP},
				}
			},
		}
		email := "ops@example.com"
		ports := []v1.ClusterLoadBalancerPort{
			{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS},
			{Port: 80, Protocol: v1.ClusterLoadBalancerPortProtocolHTTP},
			{Port: 55, Protocol: v1.ClusterLoadBalancerPortProtocolTCP},
		}
		result, err := s.CreateCluster(t.Context(), "c1", "sp-000000000", ports, &email)
		require.NoError(t, err)
		require.NotNil(t, result)
	})

	t.Run("読み戻しの待受ポートの要素が指定と異なれば不一致", func(t *testing.T) {
		f := newFakeSDK(t)
		s := newTestService(t, f)
		s.clusterAPI = &readMutatingClusterAPI{
			ClusterAPI: f.cluster,
			mutate: func(d *cluster.ClusterDetail) {
				d.Ports = []v1.ClusterLoadBalancerPort{
					{Port: 80, Protocol: v1.ClusterLoadBalancerPortProtocolHTTP},
					{Port: 55, Protocol: v1.ClusterLoadBalancerPortProtocolTCP},
				}
			},
		}
		email := "ops@example.com"
		ports := []v1.ClusterLoadBalancerPort{
			{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS},
			{Port: 55, Protocol: v1.ClusterLoadBalancerPortProtocolTCP},
		}
		_, err := s.CreateCluster(t.Context(), "c1", "sp-000000000", ports, &email)
		require.Error(t, err)
		require.Contains(t, err.Error(), "作成したクラスタ \"c1\" の応答が指定内容と一致しません")
		require.Contains(t, err.Error(), "待受ポート")
	})

	t.Run("作成 API のエラーを伝播", func(t *testing.T) {
		f := newFakeSDK(t)
		f.createClusterErr = errors.New("create cluster failed")
		s := newTestService(t, f)

		_, err := s.CreateCluster(t.Context(), "c1", "sp-000000000", nil, nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "クラスタ \"c1\" の作成に失敗しました")
	})
}

func TestClusterPortsEqual(t *testing.T) {
	https := v1.ClusterLoadBalancerPort{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS}
	http := v1.ClusterLoadBalancerPort{Port: 80, Protocol: v1.ClusterLoadBalancerPortProtocolHTTP}
	tcp55 := v1.ClusterLoadBalancerPort{Port: 55, Protocol: v1.ClusterLoadBalancerPortProtocolTCP}
	tcp56 := v1.ClusterLoadBalancerPort{Port: 56, Protocol: v1.ClusterLoadBalancerPortProtocolTCP}

	tests := []struct {
		name     string
		actual   []v1.ClusterLoadBalancerPort
		expected []v1.ClusterLoadBalancerPort
		want     bool
	}{
		{
			name:     "順序が違っても同じ集合なら一致",
			actual:   []v1.ClusterLoadBalancerPort{tcp55, http, https},
			expected: []v1.ClusterLoadBalancerPort{https, http, tcp55},
			want:     true,
		},
		{
			name:     "nil と空配列は一致",
			actual:   nil,
			expected: []v1.ClusterLoadBalancerPort{},
			want:     true,
		},
		{
			name:     "要素数が違えば不一致",
			actual:   []v1.ClusterLoadBalancerPort{https},
			expected: []v1.ClusterLoadBalancerPort{https, http},
			want:     false,
		},
		{
			name:     "同じポート番号でプロトコルが違えば不一致",
			actual:   []v1.ClusterLoadBalancerPort{tcp55, {Port: 55, Protocol: v1.ClusterLoadBalancerPortProtocolHTTP}},
			expected: []v1.ClusterLoadBalancerPort{tcp55, tcp56},
			want:     false,
		},
		{
			name:     "要素が一致しなければ不一致",
			actual:   []v1.ClusterLoadBalancerPort{https, tcp55},
			expected: []v1.ClusterLoadBalancerPort{https, tcp56},
			want:     false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, clusterPortsEqual(tt.actual, tt.expected))
		})
	}
}

// runWithTicksAndHook は runWithTicks と同じく時計を進めますが、各 tick の直前に
// hook を呼び出して状態を変化させることができます。
func runWithTicksAndHook(t *testing.T, s *Service, op func() error, hook func()) error {
	t.Helper()
	clock, ok := s.clock.(*fakeClock)
	require.True(t, ok, "テスト用の時計が設定されていません")
	done := make(chan error, 1)
	go func() {
		done <- op()
	}()
	for i := 0; i < 1000; i++ {
		select {
		case err := <-done:
			return err
		case <-time.After(time.Millisecond):
			hook()
			clock.Advance(DefaultPollInterval)
		}
	}
	t.Fatal("操作が完了しません")
	return nil
}
