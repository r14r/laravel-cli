# VHS Tape Script for laravel-cli
# To render: vhs laravel-cli.tape

# Output configuration
Output laravel-cli.gif

# Terminal configuration
Set Shell "zsh"
Set FontSize 16
Set Width 1200
Set Height 600
Set Padding 20
Set Theme "Dracula"
Set PlaybackSpeed 1.0

# 1. Starting demo
Sleep 1s

# 2. Check help menu
Type "laravel-cli --help"
Sleep 500ms
Enter
Sleep 3s

# 3. Clear console
Ctrl+L
Sleep 500ms

# 4. Check version details
Type "laravel-cli --version"
Sleep 500ms
Enter
Sleep 2s

# 5. Clear console
Ctrl+L
Sleep 500ms

# 6. Run sandbox dry-run deployment simulation
Type "laravel-cli --deploy --domain your-domain.com --env prod --sandbox"
Sleep 800ms
Enter
Sleep 4s

# 7. End of tape
Sleep 2s
