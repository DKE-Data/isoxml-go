package isoxml

import (
	"encoding/xml"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTaskdataUnmarshal(t *testing.T) {
	data := `
<ISO11783_TaskData 
	xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
	VersionMajor="3" 
	VersionMinor="3" 
	ManagementSoftwareManufacturer="DKE Data" 
	ManagementSoftwareVersion="0.0.1" 
	TaskControllerManufacturer="DKE Data" 
	TaskControllerVersion="1.0" 
	DataTransferOrigin="2">
	<PFD A="PFD21" B="18-1" C="Schuerpuent_2021" D="24987" E="CTR1" F="FRM1">
		<PLN A="1">
			<LSG A="1">
				<PNT A="2" C="47.48312672" D="8.906664331" E="0"/>
				<PNT A="2" C="47.481741112" D="8.907004405" E="0"/>
				<PNT A="2" C="47.481680692" D="8.906304857" E="0"/>
				<PNT A="2" C="47.481293863" D="8.906381555" E="0"/>
				<PNT A="2" C="47.481175221" D="8.905221282" E="0"/>
				<PNT A="2" C="47.482889121" D="8.904880342" E="0"/>
				<PNT A="2" C="47.48312672" D="8.906664331" E="0"/>
			</LSG>
		</PLN>
		<LSG A="5" B="Schuerpuent_Bodenbearbeitung_2_2">
			<PNT A="2" C="47.48117379" D="8.90522368" E="0"/>
			<PNT A="2" C="47.482964679" D="8.905467978" E="0"/>
		</LSG>
		<LSG A="5" B="Schuerpuent_Bodenbearbeitung_1_2">
			<PNT A="2" C="47.48288685" D="8.90488292" E="0"/>
			<PNT A="2" C="47.48123152" D="8.905806672" E="0"/>
		</LSG>
		<LSG A="5" B="Schuerpuent_Mitte_Stall_2021">
			<PNT A="2" C="47.481661975" D="8.906208846" E="0"/>
			<PNT A="2" C="47.481279635" D="8.906287386" E="0"/>
		</LSG>
		<LSG A="5" B="Schuerpuent_Sued_Stall_2021">
			<PNT A="2" C="47.481738107" D="8.906294501" E="0"/>
			<PNT A="2" C="47.481801117" D="8.906993291" E="0"/>
		</LSG>
		<LSG A="5" B="Schuerpuent_West_2021">
			<PNT A="2" C="47.482895837" D="8.904981835" E="0"/>
			<PNT A="2" C="47.481182777" D="8.905322592" E="0"/>
		</LSG>
		<LSG A="5" B="Schuerpuent_Nord_2021">
			<PNT A="2" C="47.482820671" D="8.904902196" E="0"/>
			<PNT A="2" C="47.483058241" D="8.906688056" E="0"/>
		</LSG>
		<LSG A="5" B="Schuerpuent_Ost_2021">
			<PNT A="2" C="47.483113493" D="8.906570293" E="0"/>
			<PNT A="2" C="47.481723333" D="8.906908006" E="0"/>
		</LSG>
		<LSG A="5" B="Schuerpuent_Sued_Innovationsschü">
			<PNT A="2" C="47.481240526" D="8.905209212" E="0"/>
			<PNT A="2" C="47.481355646" D="8.906371772" E="0"/>
		</LSG>
		<LSG A="5" B="AB 210903 19_27_06">
			<PNT A="2" C="47.4828963" D="8.90498688" E="0"/>
			<PNT A="2" C="47.48118324" D="8.90532764" E="0"/>
		</LSG>
		<FRM A="FRM1" B="Swiss Future Farm"/>
		<CTR A="CTR1" B="Swiss Future Company"/>
	</PFD>
	<FRM A="FRM1" B="Swiss Future Farm"/>
	<CTR A="CTR1" B="Swiss Future Company"/>
</ISO11783_TaskData>
	`
	var taskdata ISO11783TaskData
	err := xml.Unmarshal([]byte(data), &taskdata)
	assert.NoError(t, err)
	if assert.Len(t, taskdata.Partfield, 1) {
		if assert.Len(t, taskdata.Partfield[0].Polygon, 1) {
			assert.Len(t, taskdata.Partfield[0].Polygon[0].LineString, 1)
			assert.Len(t, taskdata.Partfield[0].Polygon[0].LineString[0].Points, 7)
		}
	}
	assert.Equal(t, "FRM1", taskdata.Partfield[0].FarmIdRef)
	assert.Equal(t, "CTR1", taskdata.Partfield[0].CustomerIdRef)
	assert.Equal(t, "FRM1", taskdata.Farm[0].FarmId)
	assert.Equal(t, "Swiss Future Farm", taskdata.Farm[0].FarmDesignator)
	assert.Equal(t, "CTR1", taskdata.Customer[0].CustomerId)
	assert.Equal(t, "Swiss Future Company", taskdata.Customer[0].CustomerDesignator)
}

func TestGetCustomerName_WithTaskCustomerIdRef(t *testing.T) {
	taskData := &ISO11783TaskData{
		Customer: []*Customer{
			{CustomerId: "CTR1", CustomerDesignator: "Swiss Future Company"},
		},
	}
	task := &Task{CustomerIdRef: "CTR1"}

	result := GetCustomerName(task, taskData)

	assert.Equal(t, "Swiss Future Company", result)
}

func TestGetCustomerName_WithPartfieldCustomerIdRef(t *testing.T) {
	taskData := &ISO11783TaskData{
		Customer: []*Customer{
			{CustomerId: "CTR1", CustomerDesignator: "Swiss Future Company"},
		},
		Partfield: []*Partfield{
			{PartfieldId: "PFD1", CustomerIdRef: "CTR1"},
		},
	}
	task := &Task{PartfieldIdRef: "PFD1"}

	result := GetCustomerName(task, taskData)

	assert.Equal(t, "Swiss Future Company", result)
}

func TestGetCustomerName_NoCustomerFound(t *testing.T) {
	taskData := &ISO11783TaskData{
		Customer: []*Customer{
			{CustomerId: "CTR1", CustomerDesignator: "Swiss Future Company"},
		},
	}
	task := &Task{CustomerIdRef: "CTR2"}

	result := GetCustomerName(task, taskData)

	assert.Equal(t, "", result)
}

func TestGetCustomerName_PartfieldNotFound(t *testing.T) {
	taskData := &ISO11783TaskData{
		Customer: []*Customer{
			{CustomerId: "CTR1", CustomerDesignator: "Swiss Future Company"},
		},
		Partfield: []*Partfield{
			{PartfieldId: "PFD1", CustomerIdRef: "CTR1"},
		},
	}
	task := &Task{PartfieldIdRef: "PFD2"}

	result := GetCustomerName(task, taskData)

	assert.Equal(t, "", result)
}

func TestGetCustomerName_PartfieldWithoutCustomerIdRef(t *testing.T) {
	taskData := &ISO11783TaskData{
		Customer: []*Customer{
			{CustomerId: "CTR1", CustomerDesignator: "Swiss Future Company"},
		},
		Partfield: []*Partfield{
			{PartfieldId: "PFD1"},
		},
	}
	task := &Task{PartfieldIdRef: "PFD1"}

	result := GetCustomerName(task, taskData)

	assert.Equal(t, "", result)
}

func TestGetCustomerName_WithFarmCustomerIdRef(t *testing.T) {
	taskData := &ISO11783TaskData{
		Customer: []*Customer{
			{CustomerId: "CTR1", CustomerDesignator: "Swiss Future Company"},
		},
		Farm: []*Farm{
			{FarmId: "FRM1", CustomerIdRef: "CTR1"},
		},
		Partfield: []*Partfield{
			{PartfieldId: "PFD1", FarmIdRef: "FRM1"},
		},
	}
	task := &Task{PartfieldIdRef: "PFD1"}

	result := GetCustomerName(task, taskData)

	assert.Equal(t, "Swiss Future Company", result)
}

func TestGetCustomerName_PartfieldFarmNotFound(t *testing.T) {
	taskData := &ISO11783TaskData{
		Customer: []*Customer{
			{CustomerId: "CTR1", CustomerDesignator: "Swiss Future Company"},
		},
		Farm: []*Farm{
			{FarmId: "FRM1", CustomerIdRef: "CTR1"},
		},
		Partfield: []*Partfield{
			{PartfieldId: "PFD1", FarmIdRef: "FRM2"},
		},
	}
	task := &Task{PartfieldIdRef: "PFD1"}

	result := GetCustomerName(task, taskData)

	assert.Equal(t, "", result)
}

func TestGetCustomerName_FarmWithoutCustomerIdRef(t *testing.T) {
	taskData := &ISO11783TaskData{
		Customer: []*Customer{
			{CustomerId: "CTR1", CustomerDesignator: "Swiss Future Company"},
		},
		Farm: []*Farm{
			{FarmId: "FRM1"},
		},
		Partfield: []*Partfield{
			{PartfieldId: "PFD1", FarmIdRef: "FRM1"},
		},
	}
	task := &Task{PartfieldIdRef: "PFD1"}

	result := GetCustomerName(task, taskData)

	assert.Equal(t, "", result)
}
