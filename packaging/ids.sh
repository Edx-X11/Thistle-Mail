#!/bin/sh
# Prints the -ldflags that tell a build which IDs it signs in with. They come from the repository's settings; empty is fine.
e=github.com/Edx-X11/Thistle-Mail/internal/engine
echo "-X $e.MicrosoftClient=${MS_CLIENT_ID:-} -X $e.GoogleClient=${GOOGLE_CLIENT_ID:-} -X $e.GoogleSecret=${GOOGLE_CLIENT_SECRET:-} -X $e.YahooClient=${YAHOO_CLIENT_ID:-} -X $e.YahooSecret=${YAHOO_CLIENT_SECRET:-}${UPDATE_TEST:+ -X github.com/Edx-X11/Thistle-Mail/internal/update.Test=$UPDATE_TEST}"
