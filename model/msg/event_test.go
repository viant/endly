package msg

import (
	"github.com/stretchr/testify/assert"
	"os"
	"testing"
)

func TestEvent_Type(t *testing.T) {
	{
		var event = NewEvent(NewSleepEvent(100))
		assert.EqualValues(t, "msg_SleepEvent", event.Type())
	}
	{
		var event = NewEvent(os.File{})
		assert.EqualValues(t, "os_File", event.Type())
	}
	{
		var value *os.File = nil
		var event = NewEvent(value)
		assert.EqualValues(t, "os_File", event.Type())
	}
	{
		var value interface{} = nil
		var event = NewEvent(value)
		assert.EqualValues(t, "<nil>", event.Type())
	}
}

func TestEventsDrain(t *testing.T) {
	buffer := NewEvents()
	publish := buffer.AsListener()
	first, second := NewEvent("first"), NewEvent("second")
	publish(first)
	publish(second)
	drained := buffer.Drain()
	assert.Nil(t, buffer.Events)
	third := NewEvent("third")
	publish(third)
	assert.Equal(t, []Event{first, second}, drained)
	assert.Equal(t, []Event{third}, buffer.Drain())
}
