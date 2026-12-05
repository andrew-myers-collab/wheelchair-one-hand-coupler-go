// Command coupler checks a splined axle coupler concept and calculates spline
// bearing stress, tooth shear and shaft torsion.
//
// Teaching demonstration only. Not load rated. Not a medical device.
package main

import "os"

func main() {
	os.Exit(App{Out: os.Stdout, Err: os.Stderr, Dir: "."}.Run(os.Args[1:]))
}
