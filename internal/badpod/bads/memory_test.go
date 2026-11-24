package bads

import "testing"

func TestGetBytes(t *testing.T) {

	const MB = 1024 * 1000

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
		{"Good MB integer", 3.4, "MB", 0, 0, 3.4 * MB, false},
		{"Good Request %", 110, "%R", MB, 3 * MB, 1.1 * MB, false},
		{"Lower case", 110, "%r", MB, 3 * MB, 1.1 * MB, false},
		{"Good Limit %", 55, "%L", MB, 3 * MB, 1689600, false},
		{"Missing Request %", 110, "%R", -1, MB, 1.1 * MB, true},
		{"Missing Limit %", 110, "%L", MB, -1, 1.1 * MB, true},
		{"Negative value 1", -110, "%L", MB, 3 * MB, 1.1 * MB, true},
		{"Negative value 2", 110, "%L", MB, -MB, 1.1 * MB, true},
		{"Negative value 3", 110, "%R", -MB, MB, 1.1 * MB, true},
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
