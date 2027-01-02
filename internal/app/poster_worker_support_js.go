//go:build poster_worker

package app

import (
	"errors"
	"sync"
	"syscall/js"
)

// awaitBrowserPromise blocks the current goroutine until the JS promise
// settles. The poster request handler runs in its own goroutine so the worker
// event loop stays free to deliver the fetch results this promise depends on.
func awaitBrowserPromise(promise js.Value) (js.Value, error) {
	ch := make(chan struct {
		value js.Value
		err   error
	}, 1)
	var once sync.Once
	var resolveFn, rejectFn js.Func
	release := func() {
		once.Do(func() {
			resolveFn.Release()
			rejectFn.Release()
		})
	}
	resolveFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		release()
		ch <- struct {
			value js.Value
			err   error
		}{value: v}
		return nil
	})
	rejectFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := "操作失败"
		if len(args) > 0 {
			reason := args[0]
			if reason.Type() == js.TypeObject {
				if m := reason.Get("message"); m.Type() == js.TypeString && m.String() != "" {
					msg = m.String()
				} else {
					msg = reason.String()
				}
			} else if reason.Type() == js.TypeString {
				msg = reason.String()
			}
		}
		release()
		ch <- struct {
			value js.Value
			err   error
		}{err: errors.New(msg)}
		return nil
	})
	promise.Call("then", resolveFn, rejectFn)
	out := <-ch
	return out.value, out.err
}
