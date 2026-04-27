package isoxml

// TimeLog declares a binary-coded data-log file collected for a Task: a
// unique Filename stem (format "TLG[0-9][0-9][0-9][0-9][0-9]") shared by a
// companion pair of files (<Filename>.XML records the fixed-value Time
// template with DataLogValue columns, <Filename>.BIN holds the records), an
// optional Filelength in bytes, and a TimeLogType code (currently only 1 =
// binary timelog file type 1, reserved for future data-logging methods).
type TimeLog struct {
	Filename    string `xml:"A,attr"`
	Filelength  uint64 `xml:"B,attr,omitempty"`
	TimeLogType string `xml:"C,attr"`
}
