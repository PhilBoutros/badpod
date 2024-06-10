package bads

import "testing"

func TestGetBytes(t *testing.T) {

	testCases := []struct {
		name          string
		target        float64
		targetUnits   string
		request       int
		limit         int
		expectedBytes int
		isErr         bool
	}{
		{"Good MB fraction", 0.5, "MB", 0, 0, 1024 * 500, false},
		{"Good MB integer", 3, "MB", 0, 0, 3 * 1024 * 1000, false},
		{"Good Request %", 110, "%R", 1000 * 1024, 3 * 1000 * 1024, 1100 * 1024, false},
		{"Good Limit %", 55, "%L", 1000 * 1024, 3 * 1000 * 1024, 1689600, false},
		{"Missing Request %", 110, "%R", -1, 1000 * 1024, 1100 * 1024, true},
		{"Missing Limit %", 110, "%L", 1000 * 1024, -1, 1100 * 1024, true},
		/*
			{"Good Millicores", 500, "M", 0, 0, 500, false},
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
		*/
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {

			bytes, err := getBytes(tc.target, tc.targetUnits, tc.request, tc.limit)

			if err != nil {
				if tc.isErr {
					// This is good
				} else {
					t.Errorf("Target %f with units of '%s' resulted in an unexpected error, %s", tc.target, tc.targetUnits, err)
					t.FailNow()
				}
			} else {
				if tc.isErr {
					t.Errorf("Target %f with units of '%s' should result in an error, but got %d", tc.target, tc.targetUnits, bytes)
					t.FailNow()
				}
				if bytes != tc.expectedBytes {
					t.Errorf("Target %f with units of '%s' should result in %d bytes, but got %d", tc.target, tc.targetUnits, tc.expectedBytes, bytes)
					t.FailNow()
				}
			}
		})
	}
}
