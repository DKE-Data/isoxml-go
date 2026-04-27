package isoxml

type File struct {
	TaskData ISO11783TaskData
	Binaries map[string][]byte
}
