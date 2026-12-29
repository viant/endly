package endly

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	uuid "github.com/satori/go.uuid"
	"github.com/viant/afs/url"
	"github.com/viant/endly/internal/debug"
	"github.com/viant/endly/internal/util"
	"github.com/viant/endly/model/location"
	"github.com/viant/endly/model/msg"
	"github.com/viant/endly/service/credential"
	"github.com/viant/toolbox"
	"github.com/viant/toolbox/data"
	tudf "github.com/viant/toolbox/data/udf"
	"github.com/viant/toolbox/storage"
)

// EndlyPanic env key name to skip recover in case of panic, export ENDLY_PANIC=true
const EndlyPanic = "ENDLY_PANIC"

var serviceManagerKey = (*manager)(nil)
var deferFunctionsKey = (*[]func())(nil)

// Context represents a workflow session context/state
type Context struct {
	context         context.Context
	SessionID       string
	CLIEnabled      bool
	HasLogger       bool
	AsyncUnsafeKeys map[interface{}]bool
	Secrets         credential.SecretLookup
	Wait            *sync.WaitGroup
	Listener        msg.Listener
	Source          *location.Resource
	Debugger        *debug.Debugger
	actionPolicy    func(service, action string) error

	state   data.Map
	udfs    data.Map
	Logging *bool
	toolbox.Context
	lifetime atomic.Pointer[contextLifetime]
}

// A parent must close its children, but keeping every child Context also
// pins its state, listener, service values and event history for the session.
// Keep only the close tree. A deferred function can still own its resources.
type contextLifetime struct {
	closed   atomic.Bool
	children []*contextLifetime
	deferred *[]func()
}

func (c *Context) lifecycle() *contextLifetime {
	if life := c.lifetime.Load(); life != nil {
		return life
	}
	c.lifetime.CompareAndSwap(nil, &contextLifetime{})
	return c.lifetime.Load()
}

func (c *Context) Background() context.Context {
	if c.context != nil {
		return c.context
	}
	c.context = context.Background()
	return c.context
}

// SetBackground sets the standard context used by services for cancellation and deadlines.
// Callers must not replace it while an operation is executing.
func (c *Context) SetBackground(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	c.context = ctx
}

func (c *Context) SetActionPolicy(policy func(service, action string) error) {
	c.actionPolicy = policy
}

func (c *Context) AuthorizeAction(service, action string) error {
	if c.actionPolicy == nil {
		return nil
	}
	return c.actionPolicy(service, action)
}

// Publish publishes event to listeners, it updates current run details like activity workflow name etc ...
func (c *Context) Publish(value interface{}) msg.Event {
	event, ok := value.(msg.Event)
	if !ok {
		event = msg.NewEvent(value)
	}
	event.SetLoggable(c.IsLoggingEnabled())
	if c.Listener != nil {
		c.Listener(event)
	}
	return event
}

// PublishWithStartEvent publishes event to listeners, it updates current run details like activity workflow name etc ...
func (c *Context) PublishWithStartEvent(value interface{}, init msg.Event) msg.Event {
	event := msg.NewEventWithInit(value, init)
	event.SetLoggable(true)
	if c.Listener != nil {
		c.Listener(event)
	}
	return event
}

// SetListener sets context event Listener
func (c *Context) SetListener(listener msg.Listener) {
	c.Listener = listener
}

// IsClosed returns true if it is closed.
func (c *Context) IsClosed() bool {
	return c.lifecycle().closed.Load()
}

// Clone clones the context.
func (c *Context) Clone() *Context {
	state := NewDefaultState(c)
	state.Apply(c.state)
	return c.cloneWithState(state)
}

// CloneWithSharedState shares the parent's state map while preserving the
// usual child cleanup lifecycle. Use it only for synchronous scopes.
func (c *Context) CloneWithSharedState() *Context {
	return c.cloneWithState(c.State())
}

func (c *Context) cloneWithState(state data.Map) *Context {
	result := &Context{}
	result.context = c.Background()
	result.actionPolicy = c.actionPolicy
	result.Wait = &sync.WaitGroup{}
	result.Context = c.Context.Clone()
	result.state = state
	result.SessionID = c.SessionID
	result.Listener = c.Listener
	result.CLIEnabled = c.CLIEnabled
	result.Secrets = c.Secrets
	result.AsyncUnsafeKeys = make(map[interface{}]bool)
	for k, v := range c.AsyncUnsafeKeys {
		result.AsyncUnsafeKeys[k] = v
	}
	parent, child := c.lifecycle(), result.lifecycle()
	if result.Contains(deferFunctionsKey) {
		result.GetInto(deferFunctionsKey, &child.deferred)
	}
	parent.children = append(parent.children, child)
	return result
}

func (c *Context) parentURLCandidates() []string {
	var result = make([]string, 0)
	if c.Source != nil {
		baseURL, _ := toolbox.URLSplit(c.Source.URL)
		result = append(result, baseURL)
	}
	currentDirectory, err := os.Getwd()
	if err == nil {
		result = append(result, toolbox.FileSchema+currentDirectory)
	}

	return result
}

// IsLoggingEnabled returns tru if logging is enabled
func (c *Context) IsLoggingEnabled() bool {
	if c.Logging == nil {
		return true
	}
	return *c.Logging
}

// SetLogging set logging on and off
func (c *Context) SetLogging(flag bool) {
	c.Logging = &flag
}

// ExpandResource substitutes any $ expression with the key value from the state map if it is present.
func (c *Context) ExpandResource(resource *location.Resource) (*location.Resource, error) {
	if resource == nil {
		return nil, msg.ReportError(fmt.Errorf("resource  was empty"))
	}
	if resource.URL == "" {
		return nil, msg.ReportError(fmt.Errorf("url was empty"))
	}

	if !strings.Contains(resource.URL, "://") {
		for _, parentCandidate := range c.parentURLCandidates() {
			service, err := storage.NewServiceForURL(parentCandidate, "")
			if err != nil {
				continue
			}
			var candidateURL = url.Join(parentCandidate, resource.URL)
			if exists, err := service.Exists(candidateURL); exists && err == nil {
				resource.URL = candidateURL
			}
		}
	}
	var result = location.NewResource(c.Expand(resource.URL), location.WithCredentials(c.Expand(resource.Credentials)))
	result.CustomKey = resource.CustomKey
	return result, nil
}

// Manager returns workflow manager or error
func (c *Context) Manager() (Manager, error) {
	if c == nil {
		return nil, fmt.Errorf("context was nil")
	}
	var manager = &manager{}
	if !c.GetInto(serviceManagerKey, &manager) {
		return nil, msg.ReportError(fmt.Errorf("failed to lookup Manager"))
	}
	return manager, nil
}

// Service returns a service fo provided id or error.
func (c *Context) Service(name string) (Service, error) {
	manager, err := c.Manager()
	if err != nil {
		return nil, err
	}
	return manager.Service(name)
}

// Deffer add function to be executed if context closes. If returns currently registered functions.
func (c *Context) Deffer(functions ...func()) []func() {
	var result *[]func()
	if !c.Contains(deferFunctionsKey) {
		var functions = make([]func(), 0)
		result = &functions
		_ = c.Put(deferFunctionsKey, result)
	} else {
		c.GetInto(deferFunctionsKey, &result)
	}
	*result = append(*result, functions...)
	c.lifecycle().deferred = result
	_ = c.Put(deferFunctionsKey, &result)
	return *result
}

// State returns a context state map.
func (c *Context) State() data.Map {
	if c.state == nil {
		c.state = NewDefaultState(c)
	}
	return c.state
}

// SetState sets a new state map
func (c *Context) SetState(state data.Map) {
	c.state = state
}

// Expand substitute $ expression if present in the text and state map.
func (c *Context) Expand(text string) string {
	state := c.State()
	return state.ExpandAsText(text)
}

// PublishAndRestore sets supplied value and returns func restoring original values
func (s *Context) PublishAndRestore(values map[string]interface{}) func() {
	var backup = map[string]interface{}{}
	for k, v := range values {
		if value, has := s.state.GetValue(k); has {
			backup[k] = value
		}
		s.state.SetValue(k, v)
	}
	return func() {
		for k, v := range backup {
			s.state.SetValue(k, v)
		}
	}
}

// NewRequest creates a new request for service and action
func (c *Context) NewRequest(serviceName, action string, rawRequest map[string]interface{}) (result interface{}, err error) {
	var service Service
	service, err = c.Service(serviceName)
	if err != nil {
		return nil, err
	}
	route, err := service.Route(action)
	if err != nil {
		return nil, err
	}

	defer func() {
		if toolbox.AsBoolean(os.Getenv("ENDLY_PANIC")) {
			return
		}
		if r := recover(); r != nil {
			var info = toolbox.AsString(rawRequest)
			if JSONSource, err := toolbox.AsJSONText(rawRequest); err == nil {
				info = JSONSource
			}
			err = fmt.Errorf("unable to create %v request: %v, %v", serviceName+":"+action, r, info)
		}
	}()
	request := route.RequestProvider()
	if route.OnRawRequest != nil {
		if err = route.OnRawRequest(c, rawRequest); err != nil {
			return nil, err
		}
	}
	err = toolbox.DefaultConverter.AssignConverted(request, rawRequest)
	return request, err
}

// AsRequest converts a source map into request for provided service and action.
func (c *Context) AsRequest(serviceName, action string, source map[string]interface{}) (request interface{}, err error) {

	expansionSource := source
	deferred := map[string]interface{}{}
	service, err := c.Service(serviceName)
	if err != nil {
		return nil, err
	}
	route, err := service.Route(action)
	if err != nil {
		return nil, err
	}
	deferFields := map[string]bool{}
	for _, field := range route.DeferredRequestFields {
		deferFields[strings.ToLower(field)] = true
	}
	if serviceName == "workflow" && action == "run" {
		for _, field := range []string{"pipeline", "init", "post", "data", "defaults"} {
			deferFields[field] = true
		}
	}
	if len(deferFields) > 0 {
		expansionSource = make(map[string]interface{}, len(source))
		for key, value := range source {
			if deferFields[strings.ToLower(key)] {
				deferred[key] = value
			} else {
				expansionSource[key] = value
			}
		}
	}
	state := c.State()
	expanded := state.Expand(expansionSource)
	expanded = util.ExpandRequestContainers(state, expansionSource, expanded)
	source = toolbox.AsMap(expanded)
	for key, value := range deferred {
		source[key] = value
	}
	if request, err = c.NewRequest(serviceName, action, source); err != nil {
		return request, fmt.Errorf("unable to create %v request %v", serviceName+":"+action, err)
	}

	return request, err
}

// Close closes this context, it executes all deferred function and set closed flag.
func (c *Context) Close() {
	c.lifecycle().close()
}

func (life *contextLifetime) close() {
	life.closed.Store(true)
	for _, child := range life.children {
		child.close()
	}
	if life.deferred != nil {
		for _, function := range *life.deferred {
			function()
		}
	}
}

//MakeAsyncSafe makes this contex async safe

func (c *Context) MakeAsyncSafe() *msg.Events {
	// Cloned contexts inherit a pointer to the parent's deferred functions.
	// Give each parallel action its own cleanup list.
	c.Context.Remove(deferFunctionsKey)
	c.lifecycle().deferred = nil
	for k := range c.AsyncUnsafeKeys {
		c.Context.Remove(k)
	}
	result := msg.NewEvents()
	c.Listener = result.AsListener()
	return result
}

var atomicInt int64

/*
NewDefaultState returns a new default state.
It comes with the following registered keys:
	* rand - random int64
	* date -  current date formatted as yyyy-MM-dd
	* time - current time formatted as yyyy-MM-dd hh:mm:ss
	* ts - current timestamp formatted  as yyyyMMddhhmmSSS
	* timestamp.XXX - timestamp in ms where XXX is time diff expression i.e 3DaysAgo, tomorrow, hourAhead
	* unix.XXX - timestamp in sec where XXX is time diff expression i.e 3DaysAgo, tomorrow, hourAhead
	* tzTime.XXX - RFC3339 formatted time where XXX is time diff expression i.e 3DaysAgo, tomorrow, hourAhead
	* tmpDir - temp directory
	* uuid.next - generate unique id
	* uuid.Get - returns previously generated unique id, or generate new
	*.env.XXX where XXX is the SessionID of the env variable to return
	* all UFD registry functions
*/

func NewDefaultState(ctx *Context) data.Map {
	if ctx == nil {
		ctx = &Context{}
	}
	var result = data.NewMap()
	result.Put("ts", time.Now().Unix())
	if ctx.udfs == nil {
		ctx.udfs = predefinedRegistry()
		ctx.udfs.Put("secrets", func(key string) interface{} {
			if ctx.Secrets == nil {
				return ""
			}
			genericCred, err := ctx.Secrets.GetCredentials(ctx.Background(), key)
			if err == nil {
				var result = make(map[string]interface{})
				if err = toolbox.DefaultConverter.AssignConverted(&result, genericCred); err == nil {
					return data.Map(result)
				}
			}
			return ""
		})
	}
	result.Put(data.UDFKey, ctx.udfs)
	return result
}

func predefinedRegistry() data.Map {
	var result = data.NewMap()
	for k, v := range tudf.Predefined {
		result[k] = v
	}
	for k, v := range PredefinedUdfs {
		result.Put(k, v)
	}
	result.Put("minuteofday", func(key string) interface{} {
		now := time.Now()
		if strings.ToLower(key) == "utc" {
			now = now.UTC()
		}
		return int(now.Minute()) + int(now.Hour())*60
	})
	result.Put("weekday", func(key string) interface{} {
		now := time.Now()
		loc := time.UTC
		if key != "" {
			if l, err := time.LoadLocation(key); err != nil {
				loc = l
			}
		}
		return now.In(loc).Weekday()
	})

	result.Put("tmpDir", func(key string) interface{} {
		tempPath := path.Join(os.TempDir(), key)
		exec.Command("mkdir -p " + tempPath)
		return tempPath
	})

	var cachedUUID uuid.UUID
	result.Put("uuid", func(key string) interface{} {
		if key == "next" {
			var err error
			cachedUUID, err = uuid.NewV4()
			if err != nil {
				return ""
			}
		}
		if len(cachedUUID) > 0 {
			return cachedUUID.String()
		}
		return ""
	})

	result.Put("generator", func(key string) interface{} {
		switch key {
		case "next":
			return atomic.AddInt64(&atomicInt, 1)
		case "prev":
			return atomic.AddInt64(&atomicInt, -1)
		case "reset":
			atomic.StoreInt64(&atomicInt, 0)
			return atomic.LoadInt64(&atomicInt)
		default:
			return atomic.LoadInt64(&atomicInt)
		}
	})

	//returns time in ms
	result.Put("timestamp", func(key string) interface{} {
		timeAt, err := toolbox.TimeAt(key)
		if err != nil {
			return nil
		}
		return int(timeAt.Unix()+timeAt.UnixNano()) / 1000000
	})
	//return time in sec
	result.Put("unix", func(key string) interface{} {
		timeAt, err := toolbox.TimeAt(key)
		if err != nil {
			return nil
		}
		return int(timeAt.Unix()+timeAt.UnixNano()) / 1000000000
	})

	//return fraction of elapsed today in supplied key locale, i.e  ${elapsedToday.UTC}
	result.Put("elapsedToday", func(key string) interface{} {
		elapsed, err := toolbox.ElapsedToday(key)
		if err != nil {
			return nil
		}
		return elapsed
	})
	//return fraction of elapsed today in supplied key timezone, i.e  ${remainingToday.Poland}
	result.Put("remainingToday", func(key string) interface{} {
		remainingToday, err := toolbox.RemainingToday(key)
		if err != nil {
			return nil
		}
		return remainingToday
	})

	//return fraction of elapsed today in supplied key timezone, i.e  ${remainingToday.Poland}
	result.Put("remainingToday", func(key string) interface{} {
		remainingToday, err := toolbox.RemainingToday(key)
		if err != nil {
			return nil
		}
		return remainingToday
	})

	result.Put("packIntWithDate", func(key string) interface{} {
		intValue := toolbox.AsInt(key)
		now := time.Now()
		dateKey := now.Year()*10000 + int(now.Month())*100 + now.Day()
		return dateKey<<32 | intValue
	})

	//return formatted time with time.RFC3339 yyyy-MM-ddThh:mm:ss.SSS Z  i.e ${tzTime.4daysAgoInUTC}

	result.Put("tzTime", func(key string) interface{} {
		timeAt, err := toolbox.TimeAt(key)
		if err != nil {
			return nil
		}
		return timeAt.Format(time.RFC3339)
	})

	//	dateKey := r.At.Year()*10000 + int(r.At.Month())*100 + r.At.Day()
	//	r.ID = (dateKey << 32) | r.OrderID

	result.Put("env", func(key string) interface{} {
		return os.Getenv(key)
	})

	result.Put("IsDefined", func(expr interface{}, data data.Map) (interface{}, error) {
		var node = data
		textExpr := toolbox.AsString(expr)
		if textExpr == "" {
			return false, nil
		}
		parts := strings.Split(textExpr, ".")
		for index, part := range parts {
			if len(node) == 0 {
				return false, nil
			}
			has := node.Has(toolbox.AsString(part))
			if !has {
				return false, nil
			}
			if index < len(parts)-1 {
				// Descend from the current node without converting or replacing
				// the value in the caller's state. A present leaf may be empty or nil.
				node = toolbox.AsMap(node.Get(part))
			}
		}
		return true, nil
	})
	return result
}
