# YouTube Live Chat gRPC

The schema comes from the official Google Streaming Live Chat code sample, licensed under Apache 2.0. This copy adds the Go package option and the import for the sample's reference to `google.protobuf.Duration`. [Google Streaming Live Chat guide](https://developers.google.com/youtube/data/live/streaming-live-chat) · [Google Developers site policies](https://developers.google.com/terms/site-policies)

The Go bindings are committed. Regeneration uses protoc 33.5, protoc-gen-go v1.36.12 and protoc-gen-go-grpc v1.6.2. With the executables on PATH, run from the repository root.

```sh
protoc -I . --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/youtube/stream_list.proto
```
