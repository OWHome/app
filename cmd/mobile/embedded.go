package main

type packedAsset struct {
	MIME string
	Gzip string
}

var dashboardAssets = map[string]packedAsset{}
var notifierArchive = ""
var notifierDigest = ""
