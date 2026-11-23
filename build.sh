set -e
#eval $(minikube -p minikube docker-env)
kubectl delete -f ./badpod.yaml || true
docker image prune -f
docker buildx build --progress plain -t badpod:v1 . 
minikube image load badpod:v1
kubectl apply -f ./badpod.yaml
