#!/bin/bash

# Edge case: Job script with no PBS directives
# This tests the parser's handling of scripts without PBS headers

echo "This is a shell script with no PBS directives"
echo "It should be handled gracefully by the parser"

# Run some basic commands
hostname
date
uptime

echo "Script completed"
