// Command winres writes the Windows resources (icon, manifest, version) that
// `go build` links into the .exe: winres -version 0.1.0 -o rsrc_windows_amd64.syso
package main

import (
	"flag"
	"log"
	"os"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	v := flag.String("version", "0.0.0", "product version")
	ico := flag.String("icon", "windows/app.ico", "icon file")
	out := flag.String("o", "rsrc_windows_amd64.syso", "output")
	flag.Parse()

	f, err := os.Open(*ico)
	check(err)
	icon, err := winres.LoadICO(f)
	check(err)
	f.Close()
	var rs winres.ResourceSet
	check(rs.SetIcon(winres.ID(3), icon))
	rs.SetManifest(winres.AppManifest{
		Identity:            winres.AssemblyIdentity{Name: "host.livingroom.app"},
		Description:         "LivingRoom",
		Compatibility:       winres.Win10AndAbove,
		ExecutionLevel:      winres.AsInvoker,
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
		LongPathAware:       true,
	})
	var vi version.Info
	vi.SetFileVersion(*v)
	vi.SetProductVersion(*v)
	for k, s := range map[string]string{
		version.ProductName: "LivingRoom", version.FileDescription: "LivingRoom",
		version.ProductVersion: *v, version.FileVersion: *v, version.OriginalFilename: "LivingRoom.exe",
	} {
		check(vi.Set(0x409, k, s))
	}
	rs.SetVersionInfo(vi)
	o, err := os.Create(*out)
	check(err)
	check(rs.WriteObject(o, winres.ArchAMD64))
	check(o.Close())
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
