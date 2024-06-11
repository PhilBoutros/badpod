package bads

import "testing"

func TestGetMillicores(t *testing.T) {

	testCases := []struct {
		name               string
		target             float64
		targetUnits        string
		request            int
		limit              int
		expectedMillicores int
		isErr              bool
	}{
		{"Good CPUs", 0.5, "C", 0, 0, 500, false},
		{"Good Millicores", 500, "M", 0, 0, 500, false},
		{"Lower case", 500, "m", 0, 0, 500, false},
		{"Good Request %", 110, "%R", 500, 1000, 550, false},
		{"Missing Request %", 110, "%R", -1, 1000, 550, true},
		{"Missing Limit %", 110, "%L", 500, -1, 550, true},
		{"Good Limit %", 40, "%L", 500, 1000, 400, false},
		{"Bad Units", 500, "XXX", 0, 0, 500, true},
		{"Bottom CPU value", 1, "M", 0, 0, 1, false},
		{"Top CPU", 10, "C", 0, 0, 10000, false},
		{"Low CPU", 0, "M", 0, 0, 0, true},
		{"High CPU millicores", 10001, "M", 0, 0, 10001, true},
		{"High CPU", 10.1, "C", 0, 0, 10100, true},
		{"Top CPU Request %", 2000, "%R", 500, 1000, 10000, false},
		{"High CPU Request %", 2001, "%R", 500, 1000, 10005, true},
		{"Nagative value", -20, "%R", 500, 1000, 1000, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {

			millicores, err := getMillicores(tc.target, tc.targetUnits, tc.request, tc.limit)

			if err != nil {
				if tc.isErr {
					// This is good
				} else {
					t.Errorf("Target %f with units of '%s' resulted in an unexpected error, %s", tc.target, tc.targetUnits, err)
					t.FailNow()
				}
			} else {
				if tc.isErr {
					t.Errorf("Target %f with units of '%s' should result in an error, but got %d", tc.target, tc.targetUnits, millicores)
					t.FailNow()
				}
				if millicores != tc.expectedMillicores {
					t.Errorf("Target %f with units of '%s' should result in %d millicores, but got %d", tc.target, tc.targetUnits, tc.expectedMillicores, millicores)
					t.FailNow()
				}
			}
		})
	}

}
