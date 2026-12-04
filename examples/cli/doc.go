// CLI is an example demonstrating how to reuse one binary/image as main
// container, init container, native sidecar and helm hook.
//
// The command is selected by the first argument, else the KEEL_COMMAND
// environment variable, else the default command "server":
//
//	go run ./examples/cli --help
//	go run ./examples/cli                # server
//	go run ./examples/cli sidecar --addr localhost:8082
//	go run ./examples/cli init
//	KEEL_COMMAND=migrate go run ./examples/cli
//	go run ./examples/cli completion zsh # shell completion
//
// Kubernetes, all containers use the same image:
//
//	spec:
//	  initContainers:
//	    - name: init
//	      image: my/app
//	      args: [init]
//	    - name: proxy
//	      image: my/app
//	      args: [sidecar]
//	      restartPolicy: Always # native sidecar
//	      startupProbe:
//	        httpGet: {path: /healthz/startup, port: 9401}
//	  containers:
//	    - name: app
//	      image: my/app # no args: default command "server"
//
// Helm hook Job, the command is named after what it does, the annotation
// decides when it runs:
//
//	metadata:
//	  annotations:
//	    helm.sh/hook: pre-install,pre-upgrade
//	spec:
//	  template:
//	    spec:
//	      restartPolicy: Never
//	      containers:
//	        - name: migrate
//	          image: my/app
//	          args: [migrate]
package main
