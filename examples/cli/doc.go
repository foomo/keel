// CLI is an example demonstrating how to reuse one binary/image as main
// container, init container, native sidecar and helm hook.
//
// The command is selected by the first argument, else the KEEL_COMMAND
// environment variable, else the default command "server":
//
//	go run ./examples/cli help
//	go run ./examples/cli                # server
//	go run ./examples/cli sidecar
//	go run ./examples/cli init-container
//	KEEL_COMMAND=pre-upgrade go run ./examples/cli
//
// Kubernetes, all containers use the same image:
//
//	spec:
//	  initContainers:
//	    - name: init
//	      image: my/app
//	      args: [init-container]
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
// Helm hook Job, the hook name doubles as command:
//
//	metadata:
//	  annotations:
//	    helm.sh/hook: pre-upgrade
//	spec:
//	  template:
//	    spec:
//	      restartPolicy: Never
//	      containers:
//	        - name: pre-upgrade
//	          image: my/app
//	          args: [pre-upgrade]
package main
