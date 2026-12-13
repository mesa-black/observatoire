<?php

namespace App\Repository;

use App\Entity\LinkedinPost;
use Doctrine\Bundle\DoctrineBundle\Repository\ServiceEntityRepository;
use Doctrine\Persistence\ManagerRegistry;

/** @extends ServiceEntityRepository<LinkedinPost> */
final class LinkedinPostRepository extends ServiceEntityRepository
{
    public function __construct(ManagerRegistry $registry)
    {
        parent::__construct($registry, LinkedinPost::class);
    }

    public function forReleve(int $number): ?LinkedinPost
    {
        return $this->findOneBy(['releveNumber' => $number]);
    }

    /** @return array<int, string> each relevé's text, by number, for the dashboard */
    public function bodies(): array
    {
        $bodies = [];
        foreach ($this->findAll() as $post) {
            $bodies[$post->getReleveNumber()] = $post->getBody();
        }

        return $bodies;
    }

    /** @return array<int, true> the relevés that have a text, for the table's mark */
    public function written(): array
    {
        $numbers = $this->createQueryBuilder('p')->select('p.releveNumber')->getQuery()->getSingleColumnResult();

        return array_fill_keys(array_map('intval', $numbers), true);
    }
}
