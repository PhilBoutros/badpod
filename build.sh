eval $(minikube -p minikube docker-env)
#export DOCKER_HOST="tcp://minikube:59501"
kubectl delete -f ./badpod.yaml
docker image prune -f
docker build -t badpod:v1 . 
kubectl apply -f ./badpod.yaml
