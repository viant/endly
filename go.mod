module github.com/viant/endly

go 1.25.8

require (
	cloud.google.com/go/container v1.52.0 // indirect
	cloud.google.com/go/firestore v1.22.0 // indirect
	cloud.google.com/go/pubsub v1.50.2
	firebase.google.com/go v3.13.0+incompatible // indirect
	github.com/ClickHouse/clickhouse-go/v2 v2.45.0
	github.com/MichaelS11/go-cql-driver v0.1.1
	github.com/Microsoft/go-winio v0.6.2 // indirect
	github.com/adrianwit/dyndb v0.2.1-0.20221210015531-e4c4fdf40805
	github.com/adrianwit/fbc v0.1.1
	github.com/adrianwit/fsc v0.2.0
	github.com/adrianwit/mgc v0.2.0
	github.com/aerospike/aerospike-client-go v4.5.2+incompatible // indirect
	github.com/aws/aws-lambda-go v1.31.0
	github.com/aws/aws-sdk-go v1.55.5
	github.com/docker/docker v28.5.2+incompatible
	github.com/docker/go-connections v0.6.0
	github.com/docker/go-units v0.5.0 // indirect
	github.com/emersion/go-smtp v0.11.1
	github.com/globalsign/mgo v0.0.0-20181015135952-eeefdecb41b8 // indirect
	github.com/go-errors/errors v1.5.1
	github.com/go-sql-driver/mysql v1.7.1
	github.com/gocql/gocql v0.0.0-20200815110948-5378c8f664e9 // indirect
	github.com/gomarkdown/markdown v0.0.0-20220310201231-552c6011c0b8
	github.com/google/gops v0.3.23
	github.com/google/uuid v1.6.0
	github.com/gorilla/websocket v1.4.2
	github.com/jhump/protoreflect v1.15.6
	github.com/klauspost/compress v1.18.3 // indirect
	github.com/klauspost/pgzip v1.2.5
	github.com/lib/pq v1.10.6
	github.com/linkedin/goavro v2.1.0+incompatible
	github.com/logrusorgru/aurora v0.0.0-20190428105938-cea283e61946
	github.com/lunixbochs/vtclean v1.0.0
	github.com/lusis/slack-test v0.0.0-20190426140909-c40012f20018 // indirect
	github.com/morikuni/aec v1.0.0 // indirect
	github.com/nlopes/slack v0.5.1-0.20190214144636-e73b432e20b0
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1
	github.com/pkg/errors v0.9.1
	github.com/satori/go.uuid v1.2.1-0.20181028125025-b2ce2384e17b
	github.com/segmentio/kafka-go v0.3.4
	github.com/stretchr/testify v1.11.1
	github.com/tebeka/selenium v0.9.10-0.20211105214847-e9100b7f5ac1
	github.com/viant/afs v1.30.1-0.20260914155934-90e95d483861
	github.com/viant/afsc v1.18.0
	// replace with bumped, released ^ afsc, will not work now
	github.com/viant/asc v0.5.2-0.20240920195908-e805e6de7865
	github.com/viant/assertly v0.9.3-0.20261112061411-d212bc137e59
	github.com/viant/bgc v0.9.0
	github.com/viant/dsc v0.23.0
	github.com/viant/dsunit v0.15.0
	github.com/viant/scy v0.35.1-0.20261024041815-3effbe45d11a
	// replace with bumped, released scy ^ will not work now
	//github.com/viant/toolbox v0.37.1-0.20240924122036-7c1afbc7c02b
	github.com/yuin/gopher-lua v1.1.1 // indirect
	golang.org/x/crypto v0.53.0 // indirect
	golang.org/x/net v0.55.0
	golang.org/x/oauth2 v0.36.0
	google.golang.org/api v0.283.0
	google.golang.org/protobuf v1.36.11
	gopkg.in/linkedin/goavro.v1 v1.0.5 // indirect
	gopkg.in/src-d/go-git.v4 v4.13.1
	gopkg.in/yaml.v2 v2.4.0
)

require (
	firebase.google.com/go/v4 v4.14.0
	github.com/ddddddO/gtree v1.10.9
	github.com/golang-jwt/jwt/v5 v5.2.2
	github.com/mattn/go-sqlite3 v1.14.18
	github.com/viant/aerospike v0.2.11-0.20241108195857-ed524b97800d
	github.com/viant/datly v0.16.1-0.20250428163746-0139a6defa80
	github.com/viant/gosh v0.3.1-0.20261013193746-35150777a1dc
	github.com/viant/parsly v0.3.3
	github.com/viant/sqlx v0.26.1-0.20261020143731-b6b291346945
	github.com/xuri/excelize/v2 v2.8.0
	github.com/viant/toolbox v0.39.1-0.20261127225347-1cf2c7d94824
	github.com/viant/xdatly/handler v0.0.0-20250418144853-029d9a05ae20
	github.com/viant/xdatly/types/core v0.0.0-20250307183722-8c84fc717b52
	github.com/viant/xdatly/types/custom v0.0.0-20240904221257-06e43f22d5f0
	github.com/yuin/goldmark v1.4.13
	golang.org/x/term v0.44.0
	gopkg.in/yaml.v3 v3.0.1
	modernc.org/sqlite v1.21.2
)

require github.com/sijms/go-ora/v2 v2.9.0

require (
	github.com/ClickHouse/ch-go v0.71.0 // indirect
	github.com/andybalholm/brotli v1.2.0 // indirect
	github.com/go-faster/city v1.0.1 // indirect
	github.com/go-faster/errors v0.7.1 // indirect
	github.com/paulmach/orb v0.12.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.35 // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/shopspring/decimal v1.4.0 // indirect
	github.com/tidwall/match v1.2.0 // indirect
	github.com/tidwall/pretty v1.2.1 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
)

require (
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/viant/dbunit v0.0.0-20261021143110-ecb95506e8cb
)

require (
	cel.dev/expr v0.25.2 // indirect
	cloud.google.com/go v0.123.0 // indirect
	cloud.google.com/go/auth v0.20.0 // indirect
	cloud.google.com/go/auth/oauth2adapt v0.2.8 // indirect
	cloud.google.com/go/compute/metadata v0.9.0 // indirect
	cloud.google.com/go/iam v1.11.0 // indirect
	cloud.google.com/go/longrunning v1.0.0 // indirect
	cloud.google.com/go/monitoring v1.29.0 // indirect
	cloud.google.com/go/pubsub/v2 v2.5.1 // indirect
	cloud.google.com/go/secretmanager v1.20.0 // indirect
	cloud.google.com/go/storage v1.62.2 // indirect
	github.com/GoogleCloudPlatform/opentelemetry-operations-go/detectors/gcp v1.32.0 // indirect
	github.com/GoogleCloudPlatform/opentelemetry-operations-go/exporter/metric v0.56.0 // indirect
	github.com/GoogleCloudPlatform/opentelemetry-operations-go/internal/resourcemapping v0.56.0 // indirect
	github.com/MicahParks/keyfunc v1.9.0 // indirect
	github.com/aerospike/aerospike-client-go/v6 v6.15.1 // indirect
	github.com/aws/aws-sdk-go-v2 v1.41.9 // indirect
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.7.11 // indirect
	github.com/aws/aws-sdk-go-v2/config v1.32.20 // indirect
	github.com/aws/aws-sdk-go-v2/credentials v1.19.19 // indirect
	github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue v1.10.7 // indirect
	github.com/aws/aws-sdk-go-v2/feature/ec2/imds v1.18.25 // indirect
	github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager v0.2.3 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.4.25 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.7.25 // indirect
	github.com/aws/aws-sdk-go-v2/internal/v4a v1.4.26 // indirect
	github.com/aws/aws-sdk-go-v2/service/dynamodb v1.17.8 // indirect
	github.com/aws/aws-sdk-go-v2/service/dynamodbstreams v1.13.27 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.13.10 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/checksum v1.9.18 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/endpoint-discovery v1.7.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.13.25 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/s3shared v1.19.25 // indirect
	github.com/aws/aws-sdk-go-v2/service/s3 v1.102.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/secretsmanager v1.41.9 // indirect
	github.com/aws/aws-sdk-go-v2/service/signin v1.1.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/sns v1.31.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/sqs v1.34.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/ssm v1.68.8 // indirect
	github.com/aws/aws-sdk-go-v2/service/sso v1.30.19 // indirect
	github.com/aws/aws-sdk-go-v2/service/ssooidc v1.36.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/sts v1.42.3 // indirect
	github.com/aws/smithy-go v1.27.0 // indirect
	github.com/blang/semver v3.5.1+incompatible // indirect
	github.com/bufbuild/protocompile v0.8.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/cncf/xds/go v0.0.0-20260202195803-dba9d589def2 // indirect
	github.com/containerd/errdefs v1.0.0 // indirect
	github.com/containerd/errdefs/pkg v0.3.0 // indirect
	github.com/containerd/log v0.1.0 // indirect
	github.com/davecgh/go-spew v1.1.2-0.20180830191138-d8f796af33cc // indirect
	github.com/decred/dcrd/dcrec/secp256k1/v4 v4.2.0 // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/emersion/go-sasl v0.0.0-20161116183048-7e096a0a6197 // indirect
	github.com/emirpasic/gods v1.18.1 // indirect
	github.com/envoyproxy/go-control-plane/envoy v1.37.0 // indirect
	github.com/envoyproxy/protoc-gen-validate v1.3.3 // indirect
	github.com/fatih/color v1.16.0 // indirect
	github.com/felixge/httpsnoop v1.0.4 // indirect
	github.com/francoispqt/gojay v1.2.13 // indirect
	github.com/fsnotify/fsnotify v1.4.9 // indirect
	github.com/go-jose/go-jose/v4 v4.1.4 // indirect
	github.com/go-logr/logr v1.4.3 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-viper/mapstructure/v2 v2.2.1 // indirect
	github.com/goccy/go-json v0.10.5 // indirect
	github.com/golang-jwt/jwt/v4 v4.5.1 // indirect
	github.com/golang/protobuf v1.5.4 // indirect
	github.com/golang/snappy v0.0.4 // indirect
	github.com/google/s2a-go v0.1.9 // indirect
	github.com/googleapis/enterprise-certificate-proxy v0.3.16 // indirect
	github.com/googleapis/gax-go/v2 v2.22.0 // indirect
	github.com/hailocab/go-hostpool v0.0.0-20160125115350-e80d13ce29ed // indirect
	github.com/jbenet/go-context v0.0.0-20150711004518-d14ea06fba99 // indirect
	github.com/jmespath/go-jmespath v0.4.0 // indirect
	github.com/kballard/go-shellquote v0.0.0-20180428030007-95032a82bc51 // indirect
	github.com/kevinburke/ssh_config v0.0.0-20190725054713-01f96b0aa0cd // indirect
	github.com/lestrrat-go/backoff/v2 v2.0.8 // indirect
	github.com/lestrrat-go/blackmagic v1.0.2 // indirect
	github.com/lestrrat-go/httpcc v1.0.1 // indirect
	github.com/lestrrat-go/iter v1.0.2 // indirect
	github.com/lestrrat-go/jwx v1.2.29 // indirect
	github.com/lestrrat-go/option v1.0.1 // indirect
	github.com/mattn/go-colorable v0.1.13 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/mazznoer/csscolorparser v0.1.3 // indirect
	github.com/mediabuyerbot/go-crx3 v1.3.1 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/moby/docker-image-spec v1.3.1 // indirect
	github.com/moby/sys/atomicwriter v0.1.0 // indirect
	github.com/moby/term v0.5.0 // indirect
	github.com/mohae/deepcopy v0.0.0-20170929034955-c48cc78d4826 // indirect
	github.com/pelletier/go-toml/v2 v2.1.1 // indirect
	github.com/planetscale/vtprotobuf v0.6.1-0.20240319094008-0393e58bdf10 // indirect
	github.com/pmezard/go-difflib v1.0.1-0.20181226105442-5d4384ee4fb2 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/richardlehane/mscfb v1.0.4 // indirect
	github.com/richardlehane/msoleps v1.0.3 // indirect
	github.com/sergi/go-diff v1.0.0 // indirect
	github.com/spiffe/go-spiffe/v2 v2.6.0 // indirect
	github.com/src-d/gcfg v1.4.0 // indirect
	github.com/tidwall/gjson v1.19.0
	github.com/tidwall/sjson v1.2.5
	github.com/viant/bigquery v0.5.4-0.20260927120042-a47888f8d2cc
	github.com/viant/cloudless v1.12.0 // indirect
	github.com/viant/dyndb v0.1.4-0.20221214043424-27654ab6ed9c // indirect
	github.com/viant/firebase v0.1.1 // indirect
	github.com/viant/gmetric v0.3.1-0.20230405233616-cc90deee60c4 // indirect
	github.com/viant/godiff v0.4.1 // indirect
	github.com/viant/govalidator v0.3.1 // indirect
	github.com/viant/igo v0.2.1 // indirect
	github.com/viant/jsonrpc v0.25.1-0.20261017043720-5809a36c92af
	github.com/viant/mcp v0.24.1
	github.com/viant/mcp-protocol v0.19.1
	github.com/viant/pgo v0.11.0 // indirect
	github.com/viant/sqlparser v0.13.1-0.20261005175605-18369aade19d // indirect
	github.com/viant/structology v0.10.1-0.20261020182740-3fac6f36235c // indirect
	github.com/viant/structql v0.5.2 // indirect
	github.com/viant/tagly v0.3.1-0.20260914020630-eadee36c3630 // indirect
	github.com/viant/velty v0.2.1-0.20230927172116-ba56497b5c85 // indirect
	github.com/viant/x v0.5.1-0.20260915043005-1bc42b9eef47 // indirect
	github.com/viant/xdatly v0.5.4-0.20250418144853-029d9a05ae20 // indirect
	github.com/viant/xdatly/extension v0.0.0-20231013204918-ecf3c2edf259 // indirect
	github.com/viant/xlsy v0.3.1 // indirect
	github.com/viant/xmlify v0.1.1 // indirect
	github.com/viant/xreflect v0.7.5-0.20260314170600-13f09f37d46e // indirect
	github.com/viant/xunsafe v0.11.0 // indirect
	github.com/xanzy/ssh-agent v0.2.1 // indirect
	github.com/xuri/efp v0.0.0-20230802181842-ad255f2331ca // indirect
	github.com/xuri/nfp v0.0.0-20230819163627-dc951e3ffe1a // indirect
	go.opencensus.io v0.24.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/detectors/gcp v1.44.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.69.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.69.0 // indirect
	go.opentelemetry.io/otel v1.44.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp v1.26.0 // indirect
	go.opentelemetry.io/otel/metric v1.44.0 // indirect
	go.opentelemetry.io/otel/sdk v1.44.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.44.0 // indirect
	go.opentelemetry.io/otel/trace v1.44.0 // indirect
	golang.org/x/mod v0.36.0 // indirect
	golang.org/x/sync v0.21.0 // indirect
	golang.org/x/sys v0.46.0 // indirect
	golang.org/x/text v0.38.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	golang.org/x/tools v0.45.0 // indirect
	google.golang.org/appengine v1.6.8 // indirect
	google.golang.org/appengine/v2 v2.0.2 // indirect
	google.golang.org/genproto v0.0.0-20260526163538-3dc84a4a5aaa // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20260526163538-3dc84a4a5aaa // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
	google.golang.org/grpc v1.81.1 // indirect
	gopkg.in/inf.v0 v0.9.1 // indirect
	gopkg.in/src-d/go-billy.v4 v4.3.2 // indirect
	gopkg.in/tomb.v1 v1.0.0-20141024135613-dd632973f1e7 // indirect
	gopkg.in/warnings.v0 v0.1.2 // indirect
	gotest.tools/v3 v3.5.1 // indirect
	lukechampine.com/uint128 v1.3.0 // indirect
	modernc.org/cc/v3 v3.40.0 // indirect
	modernc.org/ccgo/v3 v3.16.13 // indirect
	modernc.org/libc v1.22.4 // indirect
	modernc.org/mathutil v1.5.0 // indirect
	modernc.org/memory v1.5.0 // indirect
	modernc.org/opt v0.1.3 // indirect
	modernc.org/strutil v1.1.3 // indirect
	modernc.org/token v1.1.0 // indirect
)

// Pin below the known regression in xunsafe v0.11.0 (nil-pointer panic in
// datly's session-Bind path).
replace github.com/viant/xunsafe => github.com/viant/xunsafe v0.10.4-0.20260223225257-275a15956559
