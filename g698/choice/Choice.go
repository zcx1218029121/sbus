package choice

type Choice byte
type ConnectMechanismInfo Choice

const (
	NullSecurity = iota
	PasswordSecurity
	SymmetrySecurity
	SignatureSecurity
)
const (
	OadData Choice = iota
	RoadData
)
const (
	NULL Choice = iota
	Array
	Structure
	Bool
	BitString
	DoubleLong
	DoubleLongUnsigned
	OctetString = iota + 2
	VisibleString
	UTF8String = iota + 3
)

const (
	Integer = iota + 15
	Long
	Unsigned
	LongUnsigned
)
const (
	Long64 = iota + 20
	Long64unsigned
)

const (
	Enum Choice = iota + 22
	Float32
	Float64
	DateTime
	Date
	Time
	DateTimeS
)

const (
	OI Choice = iota + 80
	OAD
	ROAD
	OMD
	TI
	TSA
	MAC
	RN
	Region
	ScalerUnit
	RSD
	CSD
	MS
	SID
	SIDMAC
	COMDCB
	RCSD
)
const (
	LinkRequest Choice = iota + 1
	ConnectRequest
	ReleaseRequest
	GetRequest = iota + 2
	SetRequest
	ActionRequest
	ReportResponse
	ProxyRequest
	CompactGetRequest = iota + 61
	CompactSetRequest
	CompactProxyRequest = 73
	ErrorResponse       = 110
)
const (
	PackageRequest  Choice = iota + 126
	PackageResponse Choice = iota + 253
)
const (
	PackageResponseNormal Choice = iota + 1
	PackageResponseNormalList
)

const (
	LinkResponse Choice = iota + 129
	ConnectResponse
	RELEASEResponse
	RELEASENotification
	GetResponse
	SETResponse
	ActionResponse
	ReportNotification
	ProxyResponse
)
const (
	COMPACTGETResponse Choice = iota + 197
	COMPACTSETResponse
	COMPACTPROXYResponse = 201
	ERRORResponse        = 238
)
const (
	GetRequestNormal Choice = iota + 1
	GetRequestNormalList
	GetRequestRecord
	GetRequestRecordList
	GetRequestNext
	GetRequestMD5
	GetRequestSimplifyRecord
)

const (
	GetResponseNormal Choice = iota + 1
	GetResponseNormalList
	GetResponseRecord
	GetResponseRecordList
	GetResponseNext
	GetResponseMD5
	GetResponseSimplifyRecord
)
const (
	ReportNotificationList Choice = iota + 1
	ReportNotificationRecordList
	ReportNotificationTransData
	ReportRequestClientService
	ReportNotificationSimplifyRecord
)
const (
	Dar Choice = iota
	AResultNormal
	AResultRecord
)
const (
	SetRequestNormal Choice = iota + 1
	SetRequestNormalList
	SetThenGetRequestNormalList
)
const (
	ActionRequestNormal Choice = iota + 1
	ActionRequestNormalList
	ActionThenGetRequestNormalList
)
const (
	ActionResponseNormal Choice = iota + 1
	ActionResponseNormalList
	ActionThenGetResponseNormalList
)
const (
	ReportResponseList Choice = iota + 1
	ReportResponseRecordList
	ReportResponseTransData
	ReportResponseClientService
	ReportResponseSimplifyRecord
)
const (
	PackageRequestNormal Choice = iota + 1
	PackageRequestNormalList
)

const (
	ProxyGetRequestList = iota + 1
	ProxyGetRequestRecord
	ProxySetRequestList
	ProxySetThenGetRequestList
	ProxyActionRequestList
	ProxyActionThenGetRequestList
	ProxyTransCommandRequest
)
const (
	ProxyGetResponseList = iota + 1
	ProxyGetResponseRecord
	ProxySetResponseList
	ProxySetThenGetResponseList
	ProxyActionResponseList
	ProxyActionThenGetResponseList
	ProxyTransCommandResponse
)
