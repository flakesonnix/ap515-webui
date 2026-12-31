# Fish completion for ap515-webui
# Install to ~/.config/fish/completions/ap515-webui.fish

complete -c ap515-webui -o listen -l listen -r -F -d 'Listen address'
complete -c ap515-webui -o ap-url -l ap-url -r -F -d 'Access point URL'
complete -c ap515-webui -o ap-user -l ap-user -r -F -d 'Access point username'
complete -c ap515-webui -o state-dir -l state-dir -r -F -d 'State directory'
complete -c ap515-webui -o token -l token -r -F -d 'Authentication token'
complete -c ap515-webui -o timeout -l timeout -r -F -d 'Request timeout'
complete -c ap515-webui -o mock -l mock -d 'Use mock access point'
complete -c ap515-webui -o once -l once -d 'Run once and exit'
complete -c ap515-webui -o version -l version -d 'Show version and exit'
