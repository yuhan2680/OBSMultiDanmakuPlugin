# Media test fixture

`avc-aac.flv` contains 1.2 seconds of generated solid-color video and a generated sine wave. It exercises H.264 B-frame timestamps, regular IDRs and AAC-LC. Recreate it with FFmpeg as a development tool.

```sh
ffmpeg -f lavfi -i color=c=navy:s=96x64:r=10 -f lavfi -i sine=frequency=440:sample_rate=44100 -t 1.2 -c:v libx264 -preset medium -g 5 -bf 2 -x264-params scenecut=0 -pix_fmt yuv420p -c:a aac -b:a 48k -map_metadata -1 -y avc-aac.flv
```
