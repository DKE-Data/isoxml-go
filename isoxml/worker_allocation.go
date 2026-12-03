package isoxml

// WorkerAllocation records the allocation of a Worker to a task, with the
// start/stop time and the changes of the worker allocation inside the task
// pinned by an embedded AllocationStamp.
type WorkerAllocation struct {
	WorkerIdRef     string           `xml:"A,attr"`
	AllocationStamp *AllocationStamp `xml:"ASP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}
