package ingest

import (
	"bufio"
	system "os"
)

var ReadLines = bufio.NewReader

var Write = system.WriteFile
var Create = system.Create
var CreateTemp = system.CreateTemp
var OpenFile = system.OpenFile
var Remove = system.Remove
var RemoveAll = system.RemoveAll
var Rename = system.Rename
var Mkdir = system.Mkdir
var MkdirAll = system.MkdirAll
var MkdirTemp = system.MkdirTemp
var Link = system.Link
var Open = system.Open
var ReadFile = system.ReadFile
var Symlink = system.Symlink
var Truncate = system.Truncate
var Chmod = system.Chmod
var Chown = system.Chown
var Lchown = system.Lchown
var Chtimes = system.Chtimes
var CopyFS = system.CopyFS
