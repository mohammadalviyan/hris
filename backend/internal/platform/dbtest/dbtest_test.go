package dbtest

import "testing"

func TestCheckNotDevDB(t *testing.T) {
	const (
		dev       = "postgres://hris_app:x@localhost:5432/hris?sslmode=disable"
		testApp   = "postgres://hris_app:x@localhost:5432/hris_test?sslmode=disable"
		testOwner = "postgres://hris_owner:y@localhost:5432/hris_test?sslmode=disable"
	)
	tests := []struct {
		name    string
		devURL  string
		urls    []string
		wantErr bool
	}{
		{name: "no dev url", devURL: "", urls: []string{dev}},
		{name: "separate test database", devURL: dev, urls: []string{testApp, testOwner}},
		{name: "app url is the dev database", devURL: dev, urls: []string{dev, testOwner}, wantErr: true},
		{name: "owner url is the dev database", devURL: dev, urls: []string{testApp, "postgres://hris_owner:y@localhost:5432/hris"}, wantErr: true},
		{name: "same name on another port", devURL: dev, urls: []string{"postgres://hris_app:x@localhost:5433/hris"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkNotDevDB(tt.devURL, tt.urls...)
			if (err != nil) != tt.wantErr {
				t.Errorf("checkNotDevDB() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
