package cmd

import "testing"

func TestIssueArgs(t *testing.T) {
	tests := []struct {
		name    string
		status  bool
		update  bool
		due     string
		args    []string
		wantErr bool
	}{
		{name: "copy", args: []string{"c", "a", "3"}},
		{name: "copy with selection", args: []string{"c", "a", "3", "team1", "team2"}},
		{name: "copy with due", due: "2027-05-14", args: []string{"c", "a", "3"}},
		{name: "copy without number", args: []string{"c", "a"}, wantErr: true},
		{name: "copy with non-numeric number", args: []string{"c", "a", "team1"}, wantErr: true},
		{name: "copy with zero", args: []string{"c", "a", "0"}, wantErr: true},
		{name: "bad due", due: "14.05.2027", args: []string{"c", "a", "3"}, wantErr: true},
		{name: "status", status: true, args: []string{"c", "a"}},
		{name: "status with selection", status: true, args: []string{"c", "a", "team1"}},
		{name: "status too short", status: true, args: []string{"c"}, wantErr: true},
		{name: "status with update", status: true, update: true, args: []string{"c", "a"}, wantErr: true},
		{name: "status with due", status: true, due: "2027-05-14", args: []string{"c", "a"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldStatus, oldUpdate, oldDue := issueStatus, issueUpdate, issueDue
			t.Cleanup(func() { issueStatus, issueUpdate, issueDue = oldStatus, oldUpdate, oldDue })
			issueStatus, issueUpdate, issueDue = tt.status, tt.update, tt.due

			err := issueArgs(issueCmd, tt.args)
			if (err != nil) != tt.wantErr {
				t.Errorf("issueArgs(%v) error = %v, wantErr %v", tt.args, err, tt.wantErr)
			}
		})
	}
}
