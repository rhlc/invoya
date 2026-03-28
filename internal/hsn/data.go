package hsn

// Common HSN codes for micro-SME businesses in India.
// This covers the most frequently used codes in construction,
// hardware, and general trade.
var commonCodes = []Entry{
	// Construction materials
	{Code: "2505", Description: "Sand", GSTRate: 5, Keywords: []string{"sand", "baalu", "reti", "bajri"}},
	{Code: "2515", Description: "Marble and granite blocks", GSTRate: 12, Keywords: []string{"marble", "granite", "sangmarmar"}},
	{Code: "2523", Description: "Cement", GSTRate: 28, Keywords: []string{"cement", "sement"}},
	{Code: "2516", Description: "Granite", GSTRate: 12, Keywords: []string{"granite", "granit"}},
	{Code: "6810", Description: "Cement blocks and bricks", GSTRate: 12, Keywords: []string{"cement block", "cement brick", "block"}},

	// Bricks and ceramics
	{Code: "6901", Description: "Bricks", GSTRate: 5, Keywords: []string{"brick", "bricks", "eent", "eent"}},
	{Code: "6907", Description: "Ceramic tiles", GSTRate: 18, Keywords: []string{"tile", "tiles", "ceramic", "floor tile", "wall tile"}},
	{Code: "6905", Description: "Roofing tiles", GSTRate: 5, Keywords: []string{"roof tile", "roofing"}},

	// Steel and iron
	{Code: "7207", Description: "Steel billets", GSTRate: 18, Keywords: []string{"billet", "steel billet"}},
	{Code: "7210", Description: "Steel sheets", GSTRate: 18, Keywords: []string{"steel sheet", "gi sheet", "tin sheet", "patta"}},
	{Code: "7213", Description: "Steel wire rod", GSTRate: 18, Keywords: []string{"wire rod", "steel wire"}},
	{Code: "7214", Description: "Steel bars and rods", GSTRate: 18, Keywords: []string{"steel", "steel bar", "sariya", "rod", "tmt", "rebar", "iron rod"}},
	{Code: "7216", Description: "Steel angles and channels", GSTRate: 18, Keywords: []string{"angle", "channel", "steel angle"}},
	{Code: "7217", Description: "Steel wire", GSTRate: 18, Keywords: []string{"binding wire", "steel wire", "taar"}},
	{Code: "7306", Description: "Steel pipes and tubes", GSTRate: 18, Keywords: []string{"steel pipe", "ms pipe", "iron pipe", "gi pipe"}},
	{Code: "7318", Description: "Nuts bolts screws fasteners", GSTRate: 18, Keywords: []string{"nut", "bolt", "screw", "nail", "keel", "fastener", "washer"}},

	// Wood and plywood
	{Code: "4403", Description: "Wood logs and timber", GSTRate: 18, Keywords: []string{"wood", "timber", "lakdi", "log"}},
	{Code: "4407", Description: "Sawn wood", GSTRate: 18, Keywords: []string{"sawn wood", "plank", "takhta"}},
	{Code: "4410", Description: "Particle board", GSTRate: 18, Keywords: []string{"particle board", "chipboard"}},
	{Code: "4411", Description: "MDF board", GSTRate: 18, Keywords: []string{"mdf", "mdf board", "fibreboard"}},
	{Code: "4412", Description: "Plywood", GSTRate: 18, Keywords: []string{"plywood", "ply"}},

	// Paint and coatings
	{Code: "3208", Description: "Paint (non-aqueous)", GSTRate: 28, Keywords: []string{"enamel paint", "oil paint"}},
	{Code: "3209", Description: "Paint (aqueous)", GSTRate: 18, Keywords: []string{"emulsion", "emulsion paint", "distemper"}},
	{Code: "3210", Description: "Paint and varnish", GSTRate: 18, Keywords: []string{"paint", "varnish", "primer", "putty", "rang"}},
	{Code: "3214", Description: "Wall putty and fillers", GSTRate: 18, Keywords: []string{"putty", "wall putty", "filler"}},

	// Pipes
	{Code: "3917", Description: "PVC pipes and fittings", GSTRate: 18, Keywords: []string{"pvc pipe", "pvc", "plastic pipe", "cpvc", "upvc"}},
	{Code: "7411", Description: "Copper pipes", GSTRate: 18, Keywords: []string{"copper pipe", "copper tube"}},

	// Electrical
	{Code: "8536", Description: "Switches and sockets", GSTRate: 18, Keywords: []string{"switch", "socket", "board", "modular switch"}},
	{Code: "8544", Description: "Wire and cable", GSTRate: 18, Keywords: []string{"wire", "cable", "electrical wire", "wiring", "copper wire"}},
	{Code: "8539", Description: "LED and light bulbs", GSTRate: 12, Keywords: []string{"bulb", "led", "light", "tube light", "cfl"}},
	{Code: "8504", Description: "Transformer and inverter", GSTRate: 18, Keywords: []string{"inverter", "stabilizer", "transformer"}},

	// Glass
	{Code: "7005", Description: "Glass sheets", GSTRate: 18, Keywords: []string{"glass", "kaanch", "mirror", "sheeshe"}},
	{Code: "7016", Description: "Glass blocks", GSTRate: 18, Keywords: []string{"glass block"}},

	// Fittings and fixtures
	{Code: "7324", Description: "Steel sanitary ware", GSTRate: 18, Keywords: []string{"steel sink", "steel basin"}},
	{Code: "6910", Description: "Ceramic sanitary ware", GSTRate: 18, Keywords: []string{"basin", "toilet", "commode", "wash basin", "sanitary"}},
	{Code: "8481", Description: "Taps and valves", GSTRate: 18, Keywords: []string{"tap", "valve", "cock", "faucet", "nalka"}},

	// Tools
	{Code: "8201", Description: "Hand tools (spades, picks)", GSTRate: 12, Keywords: []string{"spade", "shovel", "pick", "belcha"}},
	{Code: "8205", Description: "Hand tools (hammers, pliers)", GSTRate: 18, Keywords: []string{"hammer", "plier", "wrench", "spanner", "screwdriver", "hathoda", "tool"}},
	{Code: "8207", Description: "Drill bits", GSTRate: 18, Keywords: []string{"drill bit", "drill"}},

	// Adhesives
	{Code: "3506", Description: "Adhesives and glue", GSTRate: 18, Keywords: []string{"adhesive", "glue", "fevicol", "m-seal", "araldite"}},

	// Waterproofing
	{Code: "6807", Description: "Bitumen sheets", GSTRate: 18, Keywords: []string{"bitumen", "tar", "waterproofing sheet"}},
	{Code: "3214", Description: "Waterproofing compound", GSTRate: 18, Keywords: []string{"waterproofing", "waterproof"}},

	// Aggregates
	{Code: "2517", Description: "Stone aggregate and gravel", GSTRate: 5, Keywords: []string{"aggregate", "gravel", "gitti", "stone chips", "crush"}},

	// Mobile and electronics (common in general trade)
	{Code: "8517", Description: "Mobile phones", GSTRate: 12, Keywords: []string{"mobile", "phone", "smartphone", "mobile phone"}},
	{Code: "8471", Description: "Computers and laptops", GSTRate: 18, Keywords: []string{"laptop", "computer", "desktop"}},

	// Services (SAC codes)
	{Code: "9954", Description: "Construction services", GSTRate: 18, Keywords: []string{"construction", "building work", "labour", "labor", "mistri"}},
	{Code: "9983", Description: "IT and software services", GSTRate: 18, Keywords: []string{"software", "it service", "website", "app development"}},
	{Code: "9963", Description: "Restaurant and food services", GSTRate: 5, Keywords: []string{"food", "restaurant", "catering", "khana"}},
	{Code: "9985", Description: "Transport and logistics", GSTRate: 18, Keywords: []string{"transport", "freight", "delivery", "shipping"}},
	{Code: "9987", Description: "Maintenance and repair", GSTRate: 18, Keywords: []string{"repair", "maintenance", "service", "amc"}},
	{Code: "9971", Description: "Financial services", GSTRate: 18, Keywords: []string{"insurance", "financial", "banking"}},
	{Code: "9972", Description: "Real estate services", GSTRate: 12, Keywords: []string{"rent", "lease", "real estate"}},
}
