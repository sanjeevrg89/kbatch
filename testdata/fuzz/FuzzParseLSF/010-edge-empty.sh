#!/bin/bash

# Edge case: Job script with no LSF directives
# This tests the parser's handling of scripts without BSUB headers

echo "This is a shell script with no LSF directives"
echo "It should be handled gracefully by the parser"

# Run some basic commands
hostname
date
uptime

echo "Script completed"
