package controller

import (
	"context"
	"reflect"
	"strconv"
	"sync"

	"github.com/go-logr/logr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

type SetupManager interface {
	SetupWithManager(mgr ctrl.Manager) error
}

type BetterReconciler[T client.Object] interface {
	Sync(ctx context.Context, obj T) error
	Remove(ctx context.Context, obj T) error
}

type BaseBetterReconciler[T client.Object] struct {
	Finalizer string
	Client    client.Client
	BetterReconciler[T]

	mu              sync.Mutex
	reversionStatus map[string]int64
}

func NewBetterReconciler[T client.Object](br BetterReconciler[T],
	finalizer string, mgr ctrl.Manager,
) reconcile.Reconciler {
	return &BaseBetterReconciler[T]{
		Finalizer:        finalizer,
		BetterReconciler: br,
		Client:           mgr.GetClient(),
	}
}

func (r *BaseBetterReconciler[T]) canPassRevCheck(req ctrl.Request, obj client.Object) bool {
	// check reversion is old, when cache reconcile request which is not the latest version
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.reversionStatus == nil {
		r.reversionStatus = map[string]int64{}
	}
	revkey := req.String()
	reqrev, _ := strconv.ParseInt(obj.GetResourceVersion(), 10, 64)
	if prerev, ok := r.reversionStatus[revkey]; ok {
		if prerev <= reqrev {
			r.reversionStatus[revkey] = reqrev
			return true
		} else {
			return false
		}
	} else {
		r.reversionStatus[revkey] = reqrev
		return true
	}
}

func (r *BaseBetterReconciler[T]) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logr.FromContextOrDiscard(ctx)

	log.Info("start reconcile")
	defer log.Info("finish reconcile")

	obj, _ := reflect.New(reflect.TypeOf(*new(T)).Elem()).Interface().(T)
	if err := r.Client.Get(ctx, req.NamespacedName, obj); err != nil {
		log.Error(err, "unable to fetch")
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if !r.canPassRevCheck(req, obj) {
		log.Info("skip reconcile, request is old")
		return ctrl.Result{}, nil
	}
	defer func() {
		// update rev after sync
		_ = r.canPassRevCheck(req, obj)
	}()

	if obj.GetDeletionTimestamp() != nil {
		log.Info("is being deleted")
		if r.Finalizer != "" && !controllerutil.ContainsFinalizer(obj, r.Finalizer) {
			return ctrl.Result{}, nil
		}
		if err := r.BetterReconciler.Remove(ctx, obj); err != nil {
			log.Error(err, "unable to remove")
			return ctrl.Result{}, err
		}
		if r.Finalizer != "" {
			controllerutil.RemoveFinalizer(obj, r.Finalizer)
		}
		if err := r.Client.Update(ctx, obj); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}
	if r.Finalizer != "" && !controllerutil.ContainsFinalizer(obj, r.Finalizer) {
		controllerutil.AddFinalizer(obj, r.Finalizer)
		if err := r.Client.Update(ctx, obj); err != nil {
			return ctrl.Result{}, err
		}
	}
	err := r.BetterReconciler.Sync(ctx, obj)
	if err != nil {
		log.Error(err, "unable to sync")
		r.reflectSetMessage(obj, err.Error())
	} else {
		r.reflectSetMessage(obj, "")
	}
	if err := r.Client.Status().Update(ctx, obj); err != nil {
		log.Error(err, "unable to update status")
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *BaseBetterReconciler[T]) reflectSetMessage(obj any, msg string) {
	v := reflect.ValueOf(obj)
	for v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}

	statusv := v.FieldByName("Status")
	if !statusv.IsValid() || statusv.Kind() != reflect.Struct {
		return
	}
	msgv := statusv.FieldByName("Message")
	if !msgv.IsValid() || msgv.Kind() != reflect.String {
		return
	}
	if msgv.CanSet() {
		msgv.SetString(msg)
	}
}
