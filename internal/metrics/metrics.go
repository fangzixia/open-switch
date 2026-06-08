// Package metrics 封装本节点的 Prometheus 指标。
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Registry 持有软交换机运行时 gauges/counters。
type Registry struct {
	activeCalls  prometheus.Gauge
	callsTotal   prometheus.Counter
	rtpPackets   prometheus.Counter
	draining     prometheus.Gauge
	clusterNodes prometheus.Gauge
}

// NewRegistry 注册并返回默认指标集。
func NewRegistry() *Registry {
	return &Registry{
		activeCalls: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "openswitch_active_calls",
			Help: "Number of active call sessions on this node",
		}),
		callsTotal: promauto.NewCounter(prometheus.CounterOpts{
			Name: "openswitch_calls_total",
			Help: "Total calls created on this node",
		}),
		rtpPackets: promauto.NewCounter(prometheus.CounterOpts{
			Name: "openswitch_rtp_packets_total",
			Help: "RTP packets processed",
		}),
		draining: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "openswitch_draining",
			Help: "1 if node is draining (no new calls)",
		}),
		clusterNodes: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "openswitch_cluster_nodes",
			Help: "Number of live nodes in cluster",
		}),
	}
}

// IncActiveCalls 新建会话时增加活跃数并累计总呼叫数。
func (r *Registry) IncActiveCalls() {
	if r == nil {
		return
	}
	r.activeCalls.Inc()
	r.callsTotal.Inc()
}

// DecActiveCalls 会话结束时减少活跃数。
func (r *Registry) DecActiveCalls() {
	if r == nil {
		return
	}
	r.activeCalls.Dec()
}

// AddRTPPackets 累加处理的 RTP 包数量。
func (r *Registry) AddRTPPackets(n float64) {
	if r == nil {
		return
	}
	r.rtpPackets.Add(n)
}

// SetDraining 更新节点排空状态指标（1/0）。
func (r *Registry) SetDraining(v bool) {
	if r == nil {
		return
	}
	if v {
		r.draining.Set(1)
	} else {
		r.draining.Set(0)
	}
}

// SetClusterNodes 更新集群可见节点数量。
func (r *Registry) SetClusterNodes(n int) {
	if r == nil {
		return
	}
	r.clusterNodes.Set(float64(n))
}
