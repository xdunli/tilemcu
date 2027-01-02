package app

type funcDef struct {
	ID        string
	RoutineID string
	BlockID   string
	Signature string
	Proto     string
	Body      string
	Source    string
}

type genCtx struct {
	proj                 *Project
	files                []GeneratedFile
	warnings             []string
	warnSet              map[string]bool
	vars                 []string
	varSet               map[string]bool
	buffers              []string
	bufferSet            map[string]bool
	bufferSizes          map[string]int
	usedModules          map[string]bool
	funcDefs             []funcDef
	funcEmitted          map[string]bool
	isrOrder             []string
	isrBodies            map[string]string
	isrSigs              map[string]string
	reached              map[string]bool
	routineNames         map[string]string
	pendingRoutineProtos string
	pendingFuncProtos    string
	pendingISRProtos     string
	pendingRoutineDefs   string
	pendingFuncDefs      string
	pendingISRDefs       string
	// Project-config / native-code regions.
	includeSet       map[string]bool
	includeOrder     []string
	macroMap         map[string]string
	globalCode       []string
	definedElsewhere map[string]bool
	arrays           map[string][]string
	arrayOrder       []string
	usesOLED         bool
	oledImages       []*oledImageGenAsset
	oledImageByBlock map[string]*oledImageGenAsset
	// Multi-instance wireless modules and generic components/sensors.
	usesLoRaMulti            bool
	loraInstances            []string
	blockInstances           map[string]string
	modelDefaultInstance     map[string]string
	componentSlots           map[string]int
	oledSlots                map[string]int
	componentDefaultInstance map[string]string
	componentModelDefault    map[string]string
	componentInitCount       map[string]int
	moduleInitCount          map[string]int
	totalComponentInits      int
	totalModuleInits         int
	varTypes                 map[string]string
	varInits                 map[string]string
	userVarOrder             []string
	usesSnprintf             bool
	usesFloatX10Format       bool
	usesATHTTP               bool
	usesControlRuntime       bool
	usesBLDC                 bool
	usesKey                  bool
	usesVision               bool
	usesTDS                  bool
	usesTJC                  bool
	usesLocker               bool
	usesRF24Link             bool
	usesLoRaMeshRuntime      bool
	loraMeshAdapters         []*loraMeshAdapter
	loraMeshAdapterByKey     map[string]*loraMeshAdapter
	usesWiFiMesh             bool
	usesBLEMesh              bool
	usesESP8266Net           bool
	usesSignalFilter         bool
	filterSlots              map[string]int
	filterSlotOrder          []string
}

type oledImageGenAsset struct {
	BlockID string
	Symbol  string
	X       int
	Y       int
	W       int
	H       int
	Data    []byte
}

type loraMeshAdapter struct {
	Inst   string
	CIdent string
	Module string
	Prefix string
	Multi  bool
}
