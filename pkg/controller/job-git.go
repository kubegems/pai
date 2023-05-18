package controller

import (
	"context"
	"fmt"
	"net/url"
	"os"

	corev1 "k8s.io/api/core/v1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
)

const (
	GitInitCloneDir = "/workspace"
)

var GitImage = GetEnv("GIT_IMAGE", "alpine/git:latest")

func GetEnv(key string, def string) string {
	if val := os.Getenv(key); val == "" {
		return def
	} else {
		return val
	}
}

func InjectGitInitContainer(ctx context.Context,
	job *paiv1beta1.Job, role *paiv1beta1.JobRole, task *batchv1alpha1.TaskSpec,
	config paiv1beta1.StorageProviderConfig, intovolname string,
) error {
	if config == nil {
		return fmt.Errorf("storage provider config not provided")
	}
	giturl := tryKeys(config, "url", "addr", "address", "giturl", "git-url", "gitUrl")
	if giturl == "" {
		return fmt.Errorf("git url not provided")
	}
	username := tryKeys(config, "username", "user", "name")
	password := tryKeys(config, "password", "pass", "pwd")
	token := tryKeys(config, "token", "tok")
	sshkey := tryKeys(config, "ssh", "key", "sshkey", "ssh-key", "sshKey")
	branch := tryKeys(config, "branch", "ref", "reference", "tag")

	gitu, err := url.Parse(giturl)
	if err != nil {
		return err
	}
	switch gitu.Scheme {
	case "http", "https":
		if username != "" && password != "" {
			gitu.User = url.UserPassword(username, password)
		}
		if token != "" {
			gitu.User = url.User(token)
		}
	case "ssh", "git+ssh", "":
		_ = sshkey
		return fmt.Errorf("ssh not supported yet")
	}

	args := []string{"clone"}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	args = append(args, "--depth=1")
	args = append(args, gitu.String())
	args = append(args, GitInitCloneDir)

	container := getInitContainer("git-init", task)
	container.Image = GitImage
	container.Command = []string{"git"}
	container.Args = args
	container.VolumeMounts = append(container.VolumeMounts, corev1.VolumeMount{
		Name: intovolname, MountPath: GitInitCloneDir,
	})
	return nil
}

func getInitContainer(name string, task *batchv1alpha1.TaskSpec) *corev1.Container {
	for i := range task.Template.Spec.InitContainers {
		if task.Template.Spec.InitContainers[i].Name == name {
			return &task.Template.Spec.InitContainers[i]
		}
	}
	task.Template.Spec.InitContainers = append(task.Template.Spec.InitContainers, corev1.Container{Name: name})
	return &task.Template.Spec.InitContainers[len(task.Template.Spec.InitContainers)-1]
}
