<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

/**
 * The LinkedIn text of each relevé.
 */
final class Version20261213013147 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'The LinkedIn text of each relevé, written in the admin and copied by hand';
    }

    public function up(Schema $schema): void
    {
        $this->addSql('CREATE TABLE linkedin_post (id INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, releve_number INTEGER NOT NULL, body CLOB NOT NULL, updated_at DATETIME NOT NULL)');
        $this->addSql('CREATE UNIQUE INDEX UNIQ_AA6BD73AE1506CB7 ON linkedin_post (releve_number)');
    }

    public function down(Schema $schema): void
    {
        $this->addSql('DROP TABLE linkedin_post');
    }
}
