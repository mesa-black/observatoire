<?php

namespace App\Entity;

use App\Repository\LinkedinPostRepository;
use Doctrine\DBAL\Types\Types;
use Doctrine\ORM\Mapping as ORM;

/**
 * The LinkedIn text that goes with a relevé, written in the admin and copied
 * by hand: nothing here talks to LinkedIn, so no LinkedIn token sits on the
 * server. In the database rather than beside the relevé: everything under
 * releves/N is sealed, and a text written after the seal would break it.
 */
#[ORM\Entity(repositoryClass: LinkedinPostRepository::class)]
#[ORM\Table(name: 'linkedin_post')]
class LinkedinPost
{
    #[ORM\Id]
    #[ORM\GeneratedValue]
    #[ORM\Column]
    private ?int $id = null;

    #[ORM\Column(unique: true)]
    private int $releveNumber;

    #[ORM\Column(type: Types::TEXT)]
    private string $body;

    #[ORM\Column(type: Types::DATETIME_IMMUTABLE)]
    private \DateTimeImmutable $updatedAt;

    public function __construct(int $releveNumber, string $body, \DateTimeImmutable $now)
    {
        $this->releveNumber = $releveNumber;
        $this->body = $body;
        $this->updatedAt = $now;
    }

    public function getReleveNumber(): int
    {
        return $this->releveNumber;
    }

    public function getBody(): string
    {
        return $this->body;
    }

    public function getUpdatedAt(): \DateTimeImmutable
    {
        return $this->updatedAt;
    }

    public function rewrite(string $body, \DateTimeImmutable $now): void
    {
        $this->body = $body;
        $this->updatedAt = $now;
    }
}
