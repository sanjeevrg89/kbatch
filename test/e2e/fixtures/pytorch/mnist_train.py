#!/usr/bin/env python3
"""
Simple PyTorch training script for testing.
"""
import torch
import torch.nn as nn
import torch.optim as optim
import time

class SimpleModel(nn.Module):
    def __init__(self):
        super(SimpleModel, self).__init__()
        self.fc1 = nn.Linear(784, 128)
        self.fc2 = nn.Linear(128, 10)
        self.relu = nn.ReLU()

    def forward(self, x):
        x = x.view(-1, 784)
        x = self.relu(self.fc1(x))
        x = self.fc2(x)
        return x

def train():
    print("Starting PyTorch training")
    print(f"CUDA available: {torch.cuda.is_available()}")

    device = torch.device("cuda" if torch.cuda.is_available() else "cpu")
    print(f"Using device: {device}")

    model = SimpleModel().to(device)
    optimizer = optim.Adam(model.parameters(), lr=0.001)
    criterion = nn.CrossEntropyLoss()

    # Generate dummy data
    batch_size = 32
    num_batches = 10

    print(f"Training with {num_batches} batches")
    start_time = time.time()

    for epoch in range(2):
        for batch_idx in range(num_batches):
            # Generate random data
            data = torch.randn(batch_size, 784).to(device)
            target = torch.randint(0, 10, (batch_size,)).to(device)

            optimizer.zero_grad()
            output = model(data)
            loss = criterion(output, target)
            loss.backward()
            optimizer.step()

            if batch_idx % 5 == 0:
                print(f"Epoch {epoch}, Batch {batch_idx}, Loss: {loss.item():.4f}")

    training_time = time.time() - start_time
    print(f"Training completed in {training_time:.2f} seconds")
    print("PyTorch training test successful")

if __name__ == "__main__":
    train()
