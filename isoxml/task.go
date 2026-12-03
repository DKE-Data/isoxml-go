package isoxml

type Task struct {
	TaskId                        string                `xml:"A,attr"`
	TaskDesignator                string                `xml:"B,attr,omitempty"`
	CustomerIdRef                 string                `xml:"C,attr,omitempty"`
	FarmIdRef                     string                `xml:"D,attr,omitempty"`
	PartfieldIdRef                string                `xml:"E,attr,omitempty"`
	ResponsibleWorkerIdRef        string                `xml:"F,attr,omitempty"`
	TaskStatus                    TaskStatus            `xml:"G,attr"`
	DefaultTreatmentZoneCode      uint8                 `xml:"H,attr,omitempty"`
	PositionLostTreatmentZoneCode uint8                 `xml:"I,attr,omitempty"`
	OutOfFieldTreatmentZoneCode   uint8                 `xml:"J,attr,omitempty"`
	TreatmentZone                 []*TreatmentZone      `xml:"TZN,omitempty"`
	Time                          []*Time               `xml:"TIM,omitempty"`
	OperTechPractice              []*OperTechPractice   `xml:"OTP,omitempty"`
	WorkerAllocation              []*WorkerAllocation   `xml:"WAN,omitempty"`
	DeviceAllocation              []*DeviceAllocation   `xml:"DAN,omitempty"`
	Connection                    []*Connection         `xml:"CNN,omitempty"`
	ProductAllocation             []*ProductAllocation  `xml:"PAN,omitempty"`
	DataLogTrigger                []*DataLogTrigger     `xml:"DLT,omitempty"`
	CommentAllocation             []*CommentAllocation  `xml:"CAN,omitempty"`
	TimeLog                       []*TimeLog            `xml:"TLG,omitempty"`
	Grid                          []*Grid               `xml:"GRD,omitempty"`
	ControlAssignment             []*ControlAssignment  `xml:"CAT,omitempty"`
	GuidanceAllocation            []*GuidanceAllocation `xml:"GAN,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// TaskStatus is the lifecycle state of a Task. ISO 11783-10:2015 §D.46.
type TaskStatus string

const (
	TaskStatusPlanned   TaskStatus = "1" // scheduled but not yet started
	TaskStatusRunning   TaskStatus = "2" // currently being executed by the TC
	TaskStatusPaused    TaskStatus = "3" // temporarily halted; can be resumed (status returns to Running)
	TaskStatusCompleted TaskStatus = "4" // finished — terminal
	TaskStatusTemplate  TaskStatus = "5" // v4+ — on start, the TC creates a copy and runs the copy; the template is not executed itself
	TaskStatusCanceled  TaskStatus = "6" // v4+ — abandoned without completing — terminal
)

const DefaultName = "---"

func GetCustomerName(task *Task, taskData *ISO11783TaskData) string {
	customerIdRef := task.CustomerIdRef
	if customerIdRef == "" && task.PartfieldIdRef != "" {
		partfield := GetPartfield(task, taskData)
		if partfield != nil && partfield.CustomerIdRef != "" {
			customerIdRef = partfield.CustomerIdRef
		} else if partfield != nil && partfield.FarmIdRef != "" {
			farm := GetFarm(partfield.FarmIdRef, taskData)
			if farm != nil {
				customerIdRef = farm.CustomerIdRef
			}
		}
	}
	if customerIdRef == "" && task.FarmIdRef != "" {
		farm := GetFarm(task.FarmIdRef, taskData)
		if farm != nil {
			customerIdRef = farm.CustomerIdRef
		}
	}

	for _, ctr := range taskData.Customer {
		if ctr.CustomerId == customerIdRef {
			return ctr.CustomerDesignator
		}
	}
	return ""
}

func GetFarmName(task *Task, taskData *ISO11783TaskData) string {
	farmIdRef := task.FarmIdRef
	if farmIdRef == "" && task.PartfieldIdRef != "" {
		partfield := GetPartfield(task, taskData)
		if partfield != nil {
			farmIdRef = partfield.FarmIdRef
		}
	}
	for _, farm := range taskData.Farm {
		if farm.FarmId == farmIdRef {
			return farm.FarmDesignator
		}
	}
	return ""
}

func GetPartfield(task *Task, taskData *ISO11783TaskData) *Partfield {
	for _, pfd := range taskData.Partfield {
		if pfd.PartfieldId == task.PartfieldIdRef {
			return pfd
		}
	}
	return nil
}

func GetFarm(farmId string, taskData *ISO11783TaskData) *Farm {
	for _, farm := range taskData.Farm {
		if farm.FarmId == farmId {
			return farm
		}
	}
	return nil
}
