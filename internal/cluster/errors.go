// errors.go 集群注册与容量相关的哨兵错误。
package cluster

import "errors"

var (
	// ErrDraining 节点处于排空状态，拒绝新呼叫注册。
	ErrDraining = errors.New("node is draining")
	// ErrCapacity 节点已达单节点最大并发呼叫数。
	ErrCapacity = errors.New("node at capacity")
	// ErrWrongNode 呼叫已绑定到其他节点，本节点不可接管。
	ErrWrongNode = errors.New("call bound to another node")
)
