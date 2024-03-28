& minikube -p minikube docker-env --shell powershell | Invoke-Expression
kubectl delete -f .\badpod.yaml
kubectl delete configmap badpod-config -n kap
docker image prune -f
docker build -t badpod:v1 . 
kubectl create configmap badpod-config --from-file=badpod-config.json -n kap
kubectl apply -f .\badpod.yaml
