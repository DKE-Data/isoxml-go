package isoxml

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// --- GetCustomerName ---

func TestGetCustomerName_DirectRef(t *testing.T) {
	task := &Task{CustomerIdRef: "CTR1"}
	td := &ISO11783TaskData{
		Customer: []*Customer{{CustomerId: "CTR1", CustomerDesignator: "Acme"}},
	}
	assert.Equal(t, "Acme", GetCustomerName(task, td))
}

func TestGetCustomerName_ViaPartfieldCustomerRef(t *testing.T) {
	task := &Task{PartfieldIdRef: "PFD1"}
	td := &ISO11783TaskData{
		Partfield: []*Partfield{{PartfieldId: "PFD1", CustomerIdRef: "CTR1"}},
		Customer:  []*Customer{{CustomerId: "CTR1", CustomerDesignator: "Acme"}},
	}
	assert.Equal(t, "Acme", GetCustomerName(task, td))
}

func TestGetCustomerName_ViaPartfieldFarmCustomerRef(t *testing.T) {
	task := &Task{PartfieldIdRef: "PFD1"}
	td := &ISO11783TaskData{
		Partfield: []*Partfield{{PartfieldId: "PFD1", FarmIdRef: "FRM1"}},
		Farm:      []*Farm{{FarmId: "FRM1", CustomerIdRef: "CTR1"}},
		Customer:  []*Customer{{CustomerId: "CTR1", CustomerDesignator: "Acme"}},
	}
	assert.Equal(t, "Acme", GetCustomerName(task, td))
}

// task carries only FarmIdRef (no CustomerIdRef, no PartfieldIdRef).
func TestGetCustomerName_ViaDirectFarmRef_H1(t *testing.T) {
	task := &Task{FarmIdRef: "FRM1"}
	td := &ISO11783TaskData{
		Farm:     []*Farm{{FarmId: "FRM1", CustomerIdRef: "CTR1"}},
		Customer: []*Customer{{CustomerId: "CTR1", CustomerDesignator: "Acme"}},
	}
	assert.Equal(t, "Acme", GetCustomerName(task, td))
}

func TestGetCustomerName_NoRefsReturnsEmpty(t *testing.T) {
	task := &Task{}
	td := &ISO11783TaskData{}
	assert.Equal(t, "", GetCustomerName(task, td))
}

// --- GetFarmName ---

func TestGetFarmName_DirectRef(t *testing.T) {
	task := &Task{FarmIdRef: "FRM1"}
	td := &ISO11783TaskData{
		Farm: []*Farm{{FarmId: "FRM1", FarmDesignator: "Farm A"}},
	}
	assert.Equal(t, "Farm A", GetFarmName(task, td))
}

// task carries only PartfieldIdRef; farm is resolved via partfield.FarmIdRef.
func TestGetFarmName_ViaPartfieldFarmRef_H2(t *testing.T) {
	task := &Task{PartfieldIdRef: "PFD1"}
	td := &ISO11783TaskData{
		Partfield: []*Partfield{{PartfieldId: "PFD1", FarmIdRef: "FRM1"}},
		Farm:      []*Farm{{FarmId: "FRM1", FarmDesignator: "Farm A"}},
	}
	assert.Equal(t, "Farm A", GetFarmName(task, td))
}

func TestGetFarmName_NoRefsReturnsEmpty(t *testing.T) {
	task := &Task{}
	td := &ISO11783TaskData{}
	assert.Equal(t, "", GetFarmName(task, td))
}
