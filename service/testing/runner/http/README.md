**Http runner service**

Http runner sends one or more HTTP request to the specified endpoint; 
it manages cookie within [SendRequest](contract.go).

| Service Id | Action | Description | Request | Response |
| --- | --- | --- | --- | --- |
| http/runner | send | Sends one or more http request to the specified endpoint. | [SendRequest](contract.go) | [SendResponse](contract.go) |
| http/runner | load | Stress test http endpoint. | [LoadRequest](contract.go) | [LoadResponse](contract.go) |


## Usage

- [Basic and conditional requests](#basic)
- [Repeating request](#repeating)
- [User defined function transformation](#udf)
- [Sequential request with data extraction](#sequential)
- [Request with validation](#assert)
- [Testing http request from cli](#cli)
- [Sending http request from inline workflow](#inline)
- [Stress testing](#load)
- [Data organization](#workflow)


<a name="basic"></a>
**Basic and conditional requests execution**

```go
	import (
		"log"
		"net/http"
		"github.com/viant/endly"
		"github.com/viant/toolbox"
		runner "github.com/viant/endly/service/testing/runner/http"
	)
	
	
	func main() {
        response := &runner.SendResponse{}
        
        err := endly.Run(context, &runner.SendRequest{
            Options:[]*toolbox.HttpOptions{
                 {
                    Key:"RequestTimeoutMs",
                    Value:12000,
                 },	
            },
            Requests: []*runner.Request{
                {
                    URL:    "http://127.0.0.1:8111/send1",
                    Method: "POST",
                    Body:   "some body",
                    Header:http.Header{
                        "User-Agent":[]string{"myUa"},
                    },
                },
                {   //Only run the second request in previous response body contains 'content1-2' fragment
                    When:   "${httpTrips.Response[0].Body}:/content1-2/",
                    URL:    "http://127.0.0.1:8111/send2",
                    Method: "POST",
                    Body:   "other body",
                },
            },
        }, response)
        if err != nil {
            log.Fatal(err)
        }
        
    }

```

A send request represents a group of http requests, Individual request run can be optionally conditioned with **When** [criteria](../../../criteria/README.md)
Each run publishes '**httpTrips**' journal to the context.State with .Response and .Request keys representing collection about the active execution.

<a name="repeating"></a>
**Repeating request**
```go


     response := &runner.SendResponse{}
     err := endly.Run(context, &runner.SendRequest{
            Requests: []*runner.Request{
    			{
    				URL:    "http://127.0.0.1:8111/send1",
    				Method: "POST",
    				Body:   "0123456789",
    				Repeater: &model.Repeater{
    					Repeat: 10,
    					
    				},
    			}
  			}
	})


```

Simply repeat 10 times post request


@http.json
```json

{
    "Requests": [
        {
            "URL": "http://testHost/ready",
            "Method": "GET",
            "Extraction": [
                {
                    "Key": "testHostStatus",
                    "RegExpr": "Current Server Status: ([A-Z]*)"
                }
            ],
            "Repeat": 150,
            "SleepTimeMs": 2000,
            "Exit": "$testHostStatus: READY"
        }
    ]
}
```

Repeat till test host status is 'READY', keep testing for status no more than 150 times with 2 second sleep.

For a server readiness probe, set `RetryConnectionRefused: true` to retry
refused connections using the request's `Repeat` and `ThinkTimeMs` settings.


<a name="udf"></a>
**User defined function transformation**

Set `ResponseUdf: InspectXLSX` to expose an XLSX response as JSON with
`format`, `sheetCount`, ordered `sheets`, and `rows` keyed by sheet name.
Text responses pass through so the same request can poll a pending export.

```go
    registerUDF, err := udf.NewRegisterRequestFromURL("udf.json")
    if err != nil {
      	log.Fatal(err)
    }
    err = endly.Run(context, registerUDF, nil)
    if err != nil {
    	log.Fatal(err)
    }
    request, err := runner.NewSendRequestFromURL("http.json")
    if err != nil {
    	log.Fatal(err)
    }
	var response = &runner.SendResponse{}
	err = endly.Run(context, request, response)
	if err != nil {
		log.Fatal(err)
		return
	}
```


@http.json
```json
{
  "Requests": [
    {
      "Method": "post",
      "URL": "http://127.0.0.1:8987/xxx?access_key=abc",
      "RequestUdf": "UserAvroWriter",
      "ResponseUdf": "AvroReader",
      "JSONBody": {
        "ID":1,
        "Desc":"abc"
      }
    }
  ] 
}
```

@udf.json
```json
{
 "Udfs": [
    {
      "Id": "UserAvroWriter",
      "Provider": "AvroWriter",
      "Params": [
        "{\"type\": \"record\", \"name\": \"user\", \"fields\": [{\"name\": \"ID\",\"type\":\"int\"},{\"name\": \"Desc\",\"type\":\"string\"}]}"
      ]
    }
  ]
}
```

[See more](./../../../udf/) how to register common codec UDF (avro, protobuf) with custom schema 


<a name="sequential"></a>
**Sequential requests with data extraction**

Create a sample job, extract its status URL, and use the extracted value in the next request.

```json
{
  "Requests": [
    {
      "Method": "POST",
      "URL": "http://${apiHost}/jobs",
      "JSONBody": {"name": "sample-job", "items": [{"id": "item-1", "quantity": 2}]},
      "Extraction": [{"Key": "statusURI", "RegExpr": "(/jobs/[0-9]+)", "Reset": true}],
      "Variables": [
        {"Name": "jobId", "From": "job.id"},
        {"Name": "statusURL", "Value": "http://${apiHost}${statusURI}"}
      ]
    },
    {
      "Method": "GET",
      "URL": "${httpTrips.Data.statusURL}"
    }
  ]
}
```

The first response can contain `{"job":{"id":42,"statusURI":"/jobs/42"}}`.
Extraction and structured variables connect the requests without hardcoding the generated identifier.

<a name="assert"></a>
**Request with validation**


@send.json
```json
{
  "Requests": [
    {
      "Method": "POST",
      "URL": "http://127.0.0.1:8080/v1/api/dummy",
      "Body": "{}"
    }
  ],
  "Expect": {
    "Responses": [
      {
        "Code": 200,
        "JSONBody": {
          "Status": "error",
          "Error": "data was empty"
        }
      }
    ]
  }
}
```


<a name="cli"></a>
**Testing http request from cli**

```bash
endly -w=action service='http/runner' action=send request='@send.json'
```


@send.json
```json
{
  "Requests": [
    {
      "Method": "POST",
      "URL": "http://127.0.0.1:8080/uri",
      "JSONBody": {
        "key1":1
      }
    }
  ]
}
```

<a name="inline"></a>
**Sending http request from inline workflow**


```bash
endly -r=http
```

@http.yaml
```yaml
pipeline:
  task1:
    action: http/runner:send
    request: "@send.json" 
```




<a name="inline_validtion"></a>
**Sending http request and validation**


```bash
endly -r=http
```

@http.yaml
```yaml
pipeline:
  task1:
    action: http/runner:send
    requests:
      - url: http://www.wp.pl
        expect:
          Code: 200
```


**Sending http request with custom http client option**


```bash
endly -r=http_with_options
```

@http_with_options.yaml
```yaml
pipeline:
  task1:
    action: http/runner:send
    options:
      FollowRedirects: false
      TimeoutMs: 3000 
        
    requests:
      - url: http://www.wp.pl
        expect:
          Code: 301
```

**Supported options with defaults:**

- _RequestTimeoutMs_      = 30 * time.Second
- _KeepAliveTimeMs_       = 30 * time.Second
- _TLSHandshakeTimeoutMs_ = 10 * time.Second
- _ExpectContinueTimeout_ = 1 * time.Second
- _IdleConnTimeout_       = 90 * time.Second
- _DualStack_             = true
- _MaxIdleConnsPerHost_   = http.DefaultMaxIdleConnsPerHost
- _MaxIdleConns_          = 100
- _FollowRedirects_		  = true
- _ResponseHeaderTimeoutMs_ time.Duration
- _TimeoutMs_               time.Duration


**Global defaults (`httpDefaults`)**

To avoid repeating the same `options:` block on every `http/runner:send` or
`http/runner:load` action (e.g. across a regression suite), publish a
`httpDefaults` map into the context state from a parent workflow's `init:`.
Every `http/runner` call then merges these values into its client options.

```yaml
init:
  httpDefaults:
    TimeoutMs: 300000
    RequestTimeoutMs: 300000
    ResponseHeaderTimeoutMs: 180000
```

Precedence (highest wins):

1. Per-action `options:` on the `http/runner:send` / `http/runner:load` action.
2. `httpDefaults` in context state.
3. Built-in 120 s fallback for `TimeoutMs` and `RequestTimeoutMs`.

Omit `httpDefaults` to keep the prior behavior; any key the action sets
explicitly still wins.


<a name="load"></a>
## Stress testing


HTTP runner provides stress testing capabilities to generate a HTTP endpoint load and to validate desired responses.


```bash
endly -r=load_test
```

[@load_test.yaml](load_test.yaml)


```yaml
init:
  testEndpoint: 127.0.0.1:8988
pipeline:
  startEndpoint:
    action: http/endpoint:listen
    port: 8988
    rotate: true
    baseDirectory: test/stress
  init:
    action: print
    message: starting load testing
  loadTest:
    action: 'http/runner:load'
    '@repeat': 100000
    assertMod: 16
    threadCount: 10
    options:
      TimeoutMs: 500
    requests:
      - Body: '000'
        Method: POST
        URL: http://${testEndpoint}/send0
        Expect:
          Body: '1000'
          Code: 200

      - Body: '111'
        Method: POST
        URL: http://${testEndpoint}/send1
        Expect:
          Body: '1111'
          Code: 200

  summary:
    action: print
    message: 'Count: $loadTest.RequestCount, QPS: $loadTest.QPS: Response: min: $loadTest.MinResponseTimeInMs ms, avg: $loadTest.AvgResponseTimeInMs ms max: $loadTest.MaxResponseTimeInMs ms, errors: $loadTest.ErrorCount, timeouts: $loadTest.TimeoutCount'
```




## Bulk requests loading for stress testing

The following workflow provide example how to bulk load request and desired response for stress testing


[@regression.yaml](regression/regression.yaml)
```yaml
init:
  testEndpoint: x.vindicosuite.com
pipeline:
  test:
    tag: Test
    subPath: use_cases/${index}*
    data:
      ${tagId}.[]Requests: '@data/*request.json'
      ${tagId}.[]Responses: '@data/*response.json'
    range: '1..002'
    template:
      info:
        action: print
        message: load testing $subPath
      load:
        action: 'http/runner:load'
        request: '@req/load'
        init:
          requests: ${data.${tagId}.Requests}
          expect:   ${data.${tagId}.Responses}
      load-info:
        action: print
        message: '$load.QPS: Response: min: $load.MinResponseTimeInMs ms, avg: $load.AvgResponseTimeInMs ms max: $load.MaxResponseTimeInMs ms'
```

Where 

- [@load.json](regression/req/load.json)

- [regression](regression) is a folder with the following structure

[![regression](regression.png)](regression)

```bash
endly -r=regression
```





<a name="data_organization"></a>
**Data organization**

Imagine a case where Payload body can be shared across various HTTP requests within the same group.


@http_send.json
```json
{
	"Requests": [
		{
			"Method": "POST",
			"URL": "http://${testHost}/uri",
			"Body": "$payload1"
		},
		{
            "Method": "POST",
            "URL": "http://${testHost}/uri",
            "Body": "$payload2"
        },
        {
            "Method": "POST",
            "URL": "http://${testHost}/uri",
            "Body": "$payload1"
        }
	]
}
```

@payloads.json
```json
{
  "payload1": {
    "k1":"some data here"
  },
  "payload2": {
      "k100":"some data here"
  }
}
```


You can use the multi resource loading: 


- [inline](./../../do) workflow format

@test.yaml
```yaml
pipeline:
  task1:
    action: http/runner:send
    request: "@send.json @payloads" 
```

