"""Small-project sparse vector search over Chinese and Latin text."""

from collections import Counter
from math import log, sqrt
import re


def features(text):
    words = Counter()
    for seq in re.findall("[一-鿿]+|[a-z0-9_]+", text.lower()):
        if seq.isascii() or len(seq) == 1:
            words[seq] += 1
        else:
            words.update(seq)
            words.update(seq[i : i + 2] for i in range(len(seq) - 1))
    return words


def search(query, corpus, k=3):
    q = features(query)
    freq = Counter()
    docs = []
    for name, chunk in corpus:
        v = features(name + " " + chunk)
        freq.update(v.keys())
        docs.append((v, name, chunk))

    def vector(c):
        return {
            x: (1 + log(n)) * (log((len(docs) + 1) / (freq[x] + 1)) + 1)
            for x, n in c.items()
        }

    def norm(v):
        return sqrt(sum(a * a for a in v.values())) or 1

    q = vector(q)
    hits = []
    for terms, name, chunk in docs:
        if q.keys().isdisjoint(terms):
            continue
        v = vector(terms)
        sim = sum(q[x] * v[x] for x in q.keys() & v.keys()) / norm(v) / norm(q)
        if sim > 0.025:
            hits.append((sim, name, chunk))
    return sorted(hits, reverse=True)[:k]
