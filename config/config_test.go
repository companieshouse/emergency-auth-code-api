package config

import (
	"os"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
)

func TestUnitGetConfig(t *testing.T) {
	Convey("Successful Get Config", t, func() {
		os.Setenv("BIND_ADDR", "123")
		config, err := Get()
		So(err, ShouldBeNil)
		So(config, ShouldNotBeNil)
		So(config.BindAddr, ShouldEqual, "123")
	})

	Convey("Config already defined", t, func() {
		os.Setenv("BIND_ADDR", "123")
		_, _ = Get()
		os.Setenv("BIND_ADDR", "456")
		config, err := Get()
		So(err, ShouldBeNil)
		So(config, ShouldNotBeNil)
		So(config.BindAddr, ShouldEqual, "123")
	})

}

func TestUnitCompanyAuthcodeAPIEnabled(t *testing.T) {
	Convey("Company authcode API feature flag", t, func() {
		for flag, expected := range map[string]bool{"": true, "true": true, "false": false, "FALSE": false, "junk": true} {
			So((&Config{FeatureFlagCompanyAuthcodeAPI: flag}).CompanyAuthcodeAPIEnabled(), ShouldEqual, expected)
		}
	})
}
