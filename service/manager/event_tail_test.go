package manager

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOperationEventTailWrapsInPublicationOrder(t *testing.T) {
	for _, limit := range []int{1, 3, 8} {
		// The queue may already have dropped events before the tail wraps.
		op := &Operation{droppedEvents: 2}
		require.Empty(t, cloneOperation(op).Events)
		var firstFull *Operation
		for i := 1; i <= 3*limit+1; i++ {
			op.retainEvent(&OperationEvent{Sequence: int64(i)}, limit)
			snapshot := cloneOperation(op)
			dropped := max(0, i-limit)
			require.Equal(t, int64(2+dropped), snapshot.DroppedEvents)
			require.Len(t, snapshot.Events, i-dropped)
			for j, event := range snapshot.Events {
				require.Equal(t, int64(dropped+j+1), event.Sequence)
			}
			if i == limit {
				firstFull = snapshot
			}
		}
		for j, event := range firstFull.Events {
			require.Equal(t, int64(j+1), event.Sequence, "later writes changed the earlier snapshot")
		}
	}
}

func TestOperationWaitOnlySnapshotsFinalState(t *testing.T) {
	op := &Operation{ID: "run", SessionID: "session"}
	for i := int64(1); i <= 7; i++ {
		op.retainEvent(&OperationEvent{Sequence: i}, 3)
	}
	session := &Session{operations: map[string]*Operation{op.ID: op}}
	s := &Service{sessions: map[string]*Session{op.SessionID: session}}
	for _, status := range []string{OperationQueued, OperationRunning, OperationCancelling} {
		op.Status = status
		snapshot, err := s.operationSnapshot(op.SessionID, op.ID, true)
		require.NoError(t, err)
		require.Nil(t, snapshot)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.WaitOperation(ctx, op.SessionID, op.ID)
	require.ErrorIs(t, err, context.Canceled)

	current, err := s.GetOperation(op.SessionID, op.ID)
	require.NoError(t, err)
	require.Equal(t, []*OperationEvent{{Sequence: 5}, {Sequence: 6}, {Sequence: 7}}, current.Events)
	list, err := s.ListOperations(op.SessionID)
	require.NoError(t, err)
	require.Len(t, list.Operations, 1)
	require.Nil(t, list.Operations[0].Events)
	require.Equal(t, int64(4), list.Operations[0].DroppedEvents)
	for _, status := range []string{OperationSucceeded, OperationFailed, OperationCancelled} {
		op.Status = status
		finished, err := s.WaitOperation(ctx, op.SessionID, op.ID)
		require.NoError(t, err)
		require.Equal(t, status, finished.Status)
		require.Equal(t, current.Events, finished.Events)
		require.Equal(t, int64(4), finished.DroppedEvents)
	}
}
