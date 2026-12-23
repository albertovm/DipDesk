module dipdesk

go 1.22.1

require (
	github.com/jchv/go-webview2 v0.0.0-00010101000000-000000000000
	golang.org/x/sys v0.30.0
	github.com/webview/webview_go v0.0.0-20240831120633-6173450d4dd6
	tinygo.org/x/bluetooth v0.14.0
)

require (
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/godbus/dbus/v5 v5.1.0 // indirect
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
	github.com/saltosystems/winrt-go v0.0.0-20240509164145-4f7860a3bd2b // indirect
	github.com/sirupsen/logrus v1.9.3 // indirect
	github.com/tinygo-org/cbgo v0.0.4 // indirect
)

replace (
	github.com/jchv/go-webview2 => ./third_party/go-webview2
	github.com/jchv/go-winloader => ./third_party/go-winloader
	github.com/go-ole/go-ole => ./third_party/go-ole
	github.com/godbus/dbus/v5 => ./third_party/dbus
	github.com/saltosystems/winrt-go => ./third_party/winrt-go
	github.com/sirupsen/logrus => ./third_party/logrus
	github.com/tinygo-org/cbgo => ./third_party/cbgo
	github.com/webview/webview_go => ./third_party/webview_go
	golang.org/x/sys => ./third_party/sys
	tinygo.org/x/bluetooth => ./third_party/bluetooth
)
