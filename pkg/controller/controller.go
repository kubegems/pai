package controller

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	_ "k8s.io/client-go/plugin/pkg/client/auth"
	pluginsv1beta1 "kubegems.io/kubegems/pkg/apis/plugins/v1beta1"
	"kubegems.io/kubegems/pkg/log"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

const ControllerConcurrency = 3

// nolint: gochecknoinits
func GetScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(pluginsv1beta1.AddToScheme(scheme))
	utilruntime.Must(paiv1beta1.AddToScheme(scheme))
	utilruntime.Must(batchv1alpha1.AddToScheme(scheme))
	utilruntime.Must(schedulingv1beta1.AddToScheme(scheme))
	return scheme
}

type Options struct {
	MetricsAddr    string `json:"metricsAddr,omitempty" description:"The address the metric endpoint binds to."`
	ProbeAddr      string `json:"probeAddr,omitempty" description:"The address the probe endpoint binds to."`
	Namespace      string `json:"namespace,omitempty" description:"Current namespace."`
	Concurrent     int    `json:"concurrent,omitempty" description:"The number of concurrent workers to run."`
	LeaderElection bool   `json:"leaderElection,omitempty" description:"Enabled leader election"`
}

func NewDefaultOptions() *Options {
	return &Options{
		MetricsAddr: "127.0.0.1:9100", // default run under kube-rbac-proxy
		ProbeAddr:   ":8081",
		Namespace:   "kubegems-pai",
		Concurrent:  ControllerConcurrency,
	}
}

func Run(ctx context.Context, options *Options) error {
	ctrl.SetLogger(log.LogrLogger)
	setupLog := ctrl.Log.WithName("setup")

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 GetScheme(),
		MetricsBindAddress:     options.MetricsAddr,
		HealthProbeBindAddress: options.ProbeAddr,
		LeaderElection:         options.LeaderElection,
		LeaderElectionID:       pai.GroupName,
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		return err
	}
	if err := Setup(ctx, mgr, options); err != nil {
		setupLog.Error(err, "unable to create plugin controller", "controller", "plugin")
		return err
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		return err
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		return err
	}
	setupLog.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		return err
	}
	return nil
}

func Setup(ctx context.Context, mgr ctrl.Manager, options *Options) error {
	cli := mgr.GetClient()
	provider := NewJuiceFSStorageProvider(cli, "")
	ssr := &StorageSetReconciler{
		provider:     provider,
		paiNamespace: options.Namespace,
		Client:       cli,
	}
	if err := ssr.SetupWithManager(mgr); err != nil {
		return err
	}
	tr := &TenantReconciler{
		provider: provider,
		Client:   cli,
	}
	if err := tr.SetupWithManager(mgr); err != nil {
		return err
	}

	volcannoProvider := &VolcanoJobProvider{
		Client: cli,
	}
	if err := volcannoProvider.SetupWithManager(mgr); err != nil {
		return err
	}

	jobr := &JobReconciler{
		Client: cli,
		NetworkProvider: &IngressNetworkProvider{
			Client: cli,
		},
		JobProvider: volcannoProvider,
	}
	if err := jobr.SetupWithManager(mgr, options.Concurrent); err != nil {
		return err
	}
	qr := &QueueReconciler{
		Client: cli,
	}
	if err := qr.SetupWithManager(mgr); err != nil {
		return err
	}

	skur := &SkuReconciler{
		Client: cli,
	}
	if err := skur.SetupWithManager(mgr); err != nil {
		return err
	}

	return nil
}
