package main

import "testing"

func TestIoreg(t *testing.T) {
	text := `+-o NanoVNA-H4@01100000  <class IOUSBHostDevice, id 0x100000abc, registered, matched, active, busy 0 (1 ms), retain 30>
    {
      "idProduct" = 22336
      "USB Product Name" = "NanoVNA-H4"
      "idVendor" = 1155
    }
    +-o IOUSBHostInterface@0  <class IOUSBHostInterface, id 0x100000abd, registered>
    | {
    |   "idProduct" = 22336
    |   "idVendor" = 1155
    | }
    | +-o AppleUSBACMData  <class AppleUSBACMData, id 0x100000ac0>
    |   +-o IOModemSerialStreamSync  <class IOModemSerialStreamSync, id 0x100000ac1>
    |     +-o IOSerialBSDClient  <class IOSerialBSDClient, id 0x100000ac2>
    |         {
    |           "IOTTYDevice" = "usbmodem4001"
    |           "IOCalloutDevice" = "/dev/cu.usbmodem4001"
    |           "IODialinDevice" = "/dev/tty.usbmodem4001"
    |         }
+-o S-A-A-2@01200000  <class IOUSBHostDevice, id 0x100000bbb>
    {
      "idVendor" = 1204
      "idProduct" = 8
    }
    +-o IOSerialBSDClient  <class IOSerialBSDClient, id 0x100000bc2>
        {
          "IOCalloutDevice" = "/dev/cu.usbmodem1201"
        }
+-o CP2102@01300000  <class IOUSBHostDevice, id 0x100000ccc>
    {
      "idVendor" = 4292
      "idProduct" = 60000
    }
    +-o IOSerialBSDClient  <class IOSerialBSDClient, id 0x100000cc2>
        {
          "IOCalloutDevice" = "/dev/cu.SLAB_USBtoUART"
        }
`
	m := parseIoreg(text)
	if m["/dev/cu.usbmodem4001"] != "0483:5740" || m["/dev/cu.usbmodem1201"] != "04b4:0008" || m["/dev/cu.SLAB_USBtoUART"] != "10c4:ea60" {
		t.Fatal(m)
	}
	if !isNanoID(m["/dev/cu.usbmodem4001"]) || !isNanoID(m["/dev/cu.usbmodem1201"]) || isNanoID(m["/dev/cu.SLAB_USBtoUART"]) {
		t.Fatal("ids")
	}
}
