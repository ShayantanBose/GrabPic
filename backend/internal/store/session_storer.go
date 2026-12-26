package store

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/aarondl/authboss/v3"
	"github.com/alexedwards/scs/v2"
)

type contextCarrier interface {
	RequestContext() context.Context
}

type sessionClientState struct {
	values map[string]string
}

func (s sessionClientState) Get(key string) (string, bool) {
	v, ok := s.values[key]
	return v, ok
}

type SCSSessionStorer struct {
	Manager *scs.SessionManager
	Logger  *slog.Logger
}

func (s *SCSSessionStorer) ReadState(r *http.Request) (authboss.ClientState, error) {
	ctx := r.Context()
	values := map[string]string{}

	for _, key := range s.Manager.Keys(ctx) {
		if v, ok := s.Manager.Get(ctx, key).(string); ok {
			values[key] = v
		}
	}
	return sessionClientState{values: values}, nil
}

func (s *SCSSessionStorer) WriteState(w http.ResponseWriter, cs authboss.ClientState, ev []authboss.ClientStateEvent) error {
	ctx, err := ctxFromWriter(w)
	if err != nil {
		s.Logger.Error("session store: failed to get context from response writer", "error", err)
		return err
	}

	for _, e := range ev {
		switch e.Kind {
		case authboss.ClientStateEventPut:
			s.Manager.Put(ctx, e.Key, e.Value)
		case authboss.ClientStateEventDel:
			s.Manager.Remove(ctx, e.Key)
		}
	}
	return nil
}

func ctxFromWriter(w http.ResponseWriter) (context.Context, error) {
	for {
		if cc, ok := w.(contextCarrier); ok {
			return cc.RequestContext(), nil
		}
		if u, ok := w.(authboss.UnderlyingResponseWriter); ok {
			w = u.UnderlyingResponseWriter()
			continue
		}
		if u, ok := w.(authboss.WrappingResponseWriter); ok {
			w = u.Unwrap()
			continue
		}
		return nil, authboss.ErrUserNotFound
	}
}
