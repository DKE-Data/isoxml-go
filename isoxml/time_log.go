package isoxml

// TimeLog declares a binary-coded data-log file collected for a Task: a
// unique Filename stem (format "TLG[0-9][0-9][0-9][0-9][0-9]") shared by a
// companion pair of files (<Filename>.XML records the fixed-value Time
// template with DataLogValue columns, <Filename>.BIN holds the records), an
// optional Filelength in bytes, and a TimeLogType code (see TimeLogType).
type TimeLog struct {
	Filename    string      `xml:"A,attr"`
	Filelength  uint64      `xml:"B,attr,omitempty"`
	TimeLogType TimeLogType `xml:"C,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// TimeLogType selects the binary timelog file format. ISO 11783-10:2015 §D.49.
// The enum is reserved for future data-logging methods; today only one value
// is defined.
type TimeLogType string

const (
	TimeLogTypeBinary1 TimeLogType = "1" // binary timelog file type 1 (per §6.8.2 / §6.8.4)
)
