#!/bin/bash

# Edge case: Job script with no Grid Engine directives
# This tests the parser's handling of scripts without SGE headers

echo "This is a shell script with no Grid Engine directives"
echo "It should be handled gracefully by the parser"

# Run some basic commands
hostname
date
uptime

echo "Script completed"
