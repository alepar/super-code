package main

// releasedDriverSHA256 is the sha256 of every version of each driver SKILL.md
// shipped while install kept no manifest. Without a manifest, a driver SKILL.md
// holding one of these is an earlier install's, which install may replace; any
// other is a conflict. Once a repo has a manifest it is never consulted.
var releasedDriverSHA256 = map[string][]string{
	"super-code": {
		"189a1f4283b1b55ad540bf6ea16827f5a3ed1a8a488899e8a61a536d8c4de0ff",
		"32bd3ba5cf15f90d25adb68781a9f21b64cdb7decbe5ad97052d2db2ea948fc5",
		"3c1206beeeceaec14fdded5767b19daaf141b2760da8cf5adace86e70e81f1de",
		"53d0abc5eef9f66f9816b4d6f2fd061d4a21b82f8608267c6bd88b8350918352",
		"6c87f6ad39f30b0e01a1bc48e5ddc829045e2ffdd6a05134022d91cb20ebac11",
		"9bf4ffb4dfbcef3a845f7b1895215d74ec127ec14d6e8299265318d05f63bfb5",
		"c29abd1163be875cce2952d0faaa5eb98cca038909174f1d85985e0beadee0f7",
		"ca48f2bf8075fd0ac966a518c6c662828e9f2013637d2587a3e2a14452eb56b0",
		"f1778d8df7e3757d197f35e9c65002830e837916ff724d69223661f97af3d5dd",
	},
	"super-roast": {
		"35c30145f06342c7b5ed4b038d228e8bdc5182dbad9bfea37bbeb7d34903fd6d",
		"41d8b913fdebec28eaa7db99f9c79a632d2d4fc8ef449380e464a249c5ec62fd",
		"711048207195c15986b7502729e2c5968a83743fa6fbf17303cb887c048ce53a",
		"85347973093572b3758c02b4a99614ded7c94cd728c35a6d1026f8ac008a87f4",
		"90fb4449d918e95f6f44b3f09358506c8afb4bec2575e946f73421f92a41ac1f",
		"942d77782662a7cf2db13133947a4d8ee51245ca0277eee0bb83ebd26a3dd84d",
		"b8a6e84245e34602c3e13248c355f1ab836d3cb5e7b69460e1f3d9fb6efd58fa",
	},
}
